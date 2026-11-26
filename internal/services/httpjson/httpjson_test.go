package httpjson

import (
	"context"
	"net/http"
	"net/http/httptest"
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
