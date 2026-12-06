package httpjson

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRetry(t *testing.T) {
	for _, tc := range []struct {
		first     int
		wantCalls int32
		wantErr   bool
	}{
		{http.StatusBadGateway, 2, false},     // retried, then OK
		{http.StatusTooManyRequests, 1, true}, // 4xx: no retry
		{http.StatusNotFound, 1, true},
	} {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == 1 {
				w.WriteHeader(tc.first)
				return
			}
			_, _ = w.Write([]byte(`{"ok": true}`))
		}))
		var v struct{ OK bool }
		err := Get(context.Background(), srv.URL, &v)
		srv.Close()
		if calls.Load() != tc.wantCalls || (err != nil) != tc.wantErr {
			t.Errorf("first=%d: calls=%d err=%v", tc.first, calls.Load(), err)
		}
	}
}

func TestPost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Q string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer tok" ||
			r.Header.Get("Content-Type") != "application/json" || in.Q != "hi" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"echo": "hi"}`))
	}))
	defer srv.Close()
	var out struct{ Echo string }
	h := http.Header{"Authorization": {"Bearer tok"}}
	if err := Post(context.Background(), srv.URL, h, map[string]string{"q": "hi"}, &out); err != nil || out.Echo != "hi" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	err := Post(context.Background(), srv.URL, http.Header{"Authorization": {"Bearer secret"}}, map[string]string{"q": "x"}, &out)
	var se StatusError
	if !errors.As(err, &se) || se.Code != http.StatusBadRequest || strings.Contains(err.Error(), "secret") {
		t.Fatalf("err = %v", err)
	}
}
