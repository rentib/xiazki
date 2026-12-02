// Package oidc is a minimal OpenID Connect relying party (authorization code
// flow with state, nonce and PKCE). It knows nothing about xiazki's users or
// sessions. Tested against Authelia; any compliant provider should work.
package oidc

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

type Config struct {
	Issuer, ClientID, ClientSecret, RedirectURL string
}

// Identity is who the provider says signed in.
type Identity struct {
	Subject  string   // stable, provider-unique id ("sub")
	Username string   // "preferred_username"
	Groups   []string // "groups"
}

type Client struct {
	cfg Config

	mu       sync.Mutex
	provider *oidc.Provider
	oauth    *oauth2.Config
	verifier *oidc.IDTokenVerifier
}

func New(cfg Config) *Client { return &Client{cfg: cfg} }

// setup discovers the provider on first use, retrying after failures, so the
// app can start while the provider is down.
func (c *Client) setup(ctx context.Context) (*oauth2.Config, *oidc.IDTokenVerifier, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.oauth == nil {
		p, err := oidc.NewProvider(ctx, c.cfg.Issuer)
		if err != nil {
			return nil, nil, fmt.Errorf("oidc discovery: %w", err)
		}
		c.oauth = &oauth2.Config{
			ClientID:     c.cfg.ClientID,
			ClientSecret: c.cfg.ClientSecret,
			RedirectURL:  c.cfg.RedirectURL,
			Endpoint:     p.Endpoint(),
			Scopes:       []string{oidc.ScopeOpenID, "profile", "groups"},
		}
		c.provider = p
		c.verifier = p.Verifier(&oidc.Config{ClientID: c.cfg.ClientID})
	}
	return c.oauth, c.verifier, nil
}

// Start begins a login. The caller redirects to redirectURL and keeps flow
// (secret) in a short-lived cookie for Finish.
func (c *Client) Start(ctx context.Context) (redirectURL, flow string, err error) {
	oc, _, err := c.setup(ctx)
	if err != nil {
		return "", "", err
	}
	state, nonce, pkce := rand.Text(), rand.Text(), oauth2.GenerateVerifier()
	u := oc.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(pkce))
	return u, state + "." + nonce + "." + pkce, nil
}

// Finish completes a login from the callback's query and the flow from Start.
func (c *Client) Finish(ctx context.Context, flow string, q url.Values) (Identity, error) {
	parts := strings.Split(flow, ".")
	if len(parts) != 3 {
		return Identity{}, errors.New("oidc: missing or malformed flow")
	}
	state, nonce, pkce := parts[0], parts[1], parts[2]
	if e := q.Get("error"); e != "" {
		return Identity{}, fmt.Errorf("oidc: provider error: %s: %s", e, q.Get("error_description"))
	}
	if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(state)) != 1 {
		return Identity{}, errors.New("oidc: state mismatch")
	}
	oc, verifier, err := c.setup(ctx)
	if err != nil {
		return Identity{}, err
	}
	tok, err := oc.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(pkce))
	if err != nil {
		return Identity{}, fmt.Errorf("oidc: exchange: %w", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok {
		return Identity{}, errors.New("oidc: no id_token in response")
	}
	idt, err := verifier.Verify(ctx, raw)
	if err != nil {
		return Identity{}, fmt.Errorf("oidc: verify: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(idt.Nonce), []byte(nonce)) != 1 {
		return Identity{}, errors.New("oidc: nonce mismatch")
	}
	var claims struct {
		Username string   `json:"preferred_username"`
		Groups   []string `json:"groups"`
	}
	if err := idt.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("oidc: claims: %w", err)
	}
	// Some providers (Authelia >= 4.39 by default) only put profile and
	// groups claims in the userinfo response, not the ID token.
	if claims.Username == "" || claims.Groups == nil {
		ui, err := c.provider.UserInfo(ctx, oauth2.StaticTokenSource(tok))
		if err != nil {
			return Identity{}, fmt.Errorf("oidc: userinfo: %w", err)
		}
		if ui.Subject != idt.Subject {
			return Identity{}, errors.New("oidc: userinfo subject mismatch")
		}
		if err := ui.Claims(&claims); err != nil {
			return Identity{}, fmt.Errorf("oidc: userinfo claims: %w", err)
		}
	}
	return Identity{Subject: idt.Subject, Username: claims.Username, Groups: claims.Groups}, nil
}
