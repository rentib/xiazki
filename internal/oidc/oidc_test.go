package oidc

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
)

// fakeProvider is a tiny OIDC provider: discovery, JWKS, token and userinfo.
type fakeProvider struct {
	*httptest.Server
	key *rsa.PrivateKey

	challenge string         // PKCE challenge from the authorize URL
	claims    map[string]any // extra ID token claims (nonce, preferred_username, ...)
	userinfo  map[string]any
}

func newFakeProvider(t *testing.T) *fakeProvider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &fakeProvider{key: key}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"issuer":                                p.URL,
			"authorization_endpoint":                p.URL + "/authorize",
			"token_endpoint":                        p.URL + "/token",
			"jwks_uri":                              p.URL + "/jwks",
			"userinfo_endpoint":                     p.URL + "/userinfo",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if r.FormValue("code") != "the-code" || base64.RawURLEncoding.EncodeToString(sum[:]) != p.challenge {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"access_token": "at", "token_type": "Bearer", "id_token": p.idToken(t)})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, p.userinfo)
	})
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Close)
	return p
}

func (p *fakeProvider) idToken(t *testing.T) string {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: p.key},
		(&jose.SignerOptions{}).WithHeader("kid", "k"))
	if err != nil {
		t.Fatal(err)
	}
	claims := map[string]any{
		"iss": p.URL, "aud": "xiazki", "sub": "sub-1",
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
	}
	for k, v := range p.claims {
		claims[k] = v
	}
	payload, _ := json.Marshal(claims)
	jws, err := signer.Sign(payload)
	if err != nil {
		t.Fatal(err)
	}
	s, err := jws.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// start runs Start and records what the provider would see in the
// authorize request; it returns the flow and the state/nonce sent.
func start(t *testing.T, p *fakeProvider, c *Client) (flow, state, nonce string) {
	t.Helper()
	redirect, flow, err := c.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(redirect)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if !strings.HasPrefix(redirect, p.URL+"/authorize?") || q.Get("code_challenge_method") != "S256" {
		t.Fatalf("redirect = %s", redirect)
	}
	p.challenge = q.Get("code_challenge")
	return flow, q.Get("state"), q.Get("nonce")
}

func callback(state string) url.Values { return url.Values{"state": {state}, "code": {"the-code"}} }

func TestFinish(t *testing.T) {
	p := newFakeProvider(t)
	c := New(Config{Issuer: p.URL, ClientID: "xiazki", ClientSecret: "s", RedirectURL: "http://app/cb"})
	ctx := context.Background()

	t.Run("claims in ID token", func(t *testing.T) {
		flow, state, nonce := start(t, p, c)
		p.claims = map[string]any{"nonce": nonce, "preferred_username": "alice", "groups": []string{"admin"}}
		p.userinfo = nil // must not be needed
		id, err := c.Finish(ctx, flow, callback(state))
		want := Identity{Subject: "sub-1", Username: "alice", Groups: []string{"admin"}}
		if err != nil || !reflect.DeepEqual(id, want) {
			t.Fatalf("got %+v, %v", id, err)
		}
	})

	t.Run("claims from userinfo", func(t *testing.T) { // Authelia's default
		flow, state, nonce := start(t, p, c)
		p.claims = map[string]any{"nonce": nonce}
		p.userinfo = map[string]any{"sub": "sub-1", "preferred_username": "bob", "groups": []string{"user"}}
		id, err := c.Finish(ctx, flow, callback(state))
		if err != nil || id.Username != "bob" || !reflect.DeepEqual(id.Groups, []string{"user"}) {
			t.Fatalf("got %+v, %v", id, err)
		}
	})

	t.Run("groups only from userinfo", func(t *testing.T) {
		flow, state, nonce := start(t, p, c)
		p.claims = map[string]any{"nonce": nonce, "preferred_username": "carol"}
		p.userinfo = map[string]any{"sub": "sub-1", "preferred_username": "carol", "groups": []string{"user"}}
		id, err := c.Finish(ctx, flow, callback(state))
		if err != nil || id.Username != "carol" || !reflect.DeepEqual(id.Groups, []string{"user"}) {
			t.Fatalf("got %+v, %v", id, err)
		}
	})

	t.Run("userinfo subject mismatch", func(t *testing.T) {
		flow, state, nonce := start(t, p, c)
		p.claims = map[string]any{"nonce": nonce}
		p.userinfo = map[string]any{"sub": "someone-else", "preferred_username": "eve"}
		if _, err := c.Finish(ctx, flow, callback(state)); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("state mismatch", func(t *testing.T) {
		flow, _, nonce := start(t, p, c)
		p.claims = map[string]any{"nonce": nonce, "preferred_username": "alice"}
		if _, err := c.Finish(ctx, flow, callback("forged")); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("nonce mismatch", func(t *testing.T) {
		flow, state, _ := start(t, p, c)
		p.claims = map[string]any{"nonce": "replayed", "preferred_username": "alice"}
		if _, err := c.Finish(ctx, flow, callback(state)); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("missing flow cookie", func(t *testing.T) {
		_, state, _ := start(t, p, c)
		if _, err := c.Finish(ctx, "", callback(state)); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("provider error", func(t *testing.T) {
		flow, state, _ := start(t, p, c)
		q := url.Values{"state": {state}, "error": {"access_denied"}}
		if _, err := c.Finish(ctx, flow, q); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestStartProviderDown(t *testing.T) {
	c := New(Config{Issuer: "http://127.0.0.1:1", ClientID: "xiazki"})
	if _, _, err := c.Start(context.Background()); err == nil {
		t.Fatal("expected discovery error")
	}
}
