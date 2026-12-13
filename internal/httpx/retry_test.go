package httpx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestDoRetriesServerErrorsOnly(t *testing.T) {
	backoff = time.Millisecond
	t.Cleanup(func() { backoff = 2 * time.Second })
	var calls atomic.Int32
	codes := []int{502, 503, 200}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(codes[min(int(calls.Add(1))-1, len(codes)-1)])
	}))
	defer srv.Close()
	get := func() (*http.Request, error) { return http.NewRequest("GET", srv.URL, nil) }
	resp, err := Do(context.Background(), srv.Client(), get)
	if err != nil || resp.StatusCode != 200 || calls.Load() != 3 {
		t.Fatalf("%v %v after %d calls", resp, err, calls.Load())
	}
	resp.Body.Close()

	// A 4xx is an answer, not a hiccup.
	calls.Store(0)
	codes = []int{404}
	resp, err = Do(context.Background(), srv.Client(), get)
	if err != nil || resp.StatusCode != 404 || calls.Load() != 1 {
		t.Fatalf("%v %v after %d calls", resp, err, calls.Load())
	}
	resp.Body.Close()
}

// A cancelled context stops the retries.
func TestDoStopsWhenCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Do(ctx, srv.Client(), func() (*http.Request, error) { return http.NewRequestWithContext(ctx, "GET", srv.URL, nil) }); err == nil {
		t.Fatal("no error after cancelling")
	}
}
