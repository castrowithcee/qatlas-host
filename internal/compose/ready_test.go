package compose

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

func TestReadyMakesOneRequestAndJudgesOnlyTheStatus(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/ok":
			w.WriteHeader(200)
		case "/redirect":
			http.Redirect(w, r, "/ok", http.StatusFound)
		default:
			w.WriteHeader(503)
		}
	}))
	defer srv.Close()
	for _, tc := range []struct {
		url    string
		status int
		want   bool
		hits   int32
	}{
		{srv.URL + "/ok", 200, true, 1},
		{srv.URL + "/down", 200, false, 1},
		{srv.URL + "/redirect", 200, false, 1},
		{"ftp://example.invalid/", 200, false, 0},
	} {
		hits.Store(0)
		k := &Checker{}
		if got := k.Ready(context.Background(), "demo", stacks.HTTPCheck{URL: tc.url, Status: tc.status, RequestTimeout: time.Minute}); got != tc.want || hits.Load() != tc.hits {
			t.Errorf("%s: ready = %v, hits = %d, want %v, %d", tc.url, got, hits.Load(), tc.want, tc.hits)
		}
	}
}
