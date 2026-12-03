package opensearch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rsdoiel/markdownweb/fetch"
)

// stalled sends part of a body of type ct and then waits for the client to leave.
func stalled(t *testing.T, ct string) (string, context.Context) {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", ct)
		w.Write([]byte("part"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(s.Close)
	ctx, cancel := context.WithCancel(context.Background())
	timer := time.AfterFunc(200*time.Millisecond, cancel)
	t.Cleanup(func() { timer.Stop(); cancel() })
	return s.URL + "/", ctx
}

func cancelled(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, context.Canceled) || !errors.Is(err, fetch.ErrUnavailable) {
		t.Errorf("error = %v; want context.Canceled and ErrUnavailable", err)
	}
}

// Discover goes on to a second file, whose refusal would hide a lost cause, so
// readFile is tested itself.
func TestACancelledFileReadIsCancelled(t *testing.T) {
	addr, ctx := stalled(t, "application/json")
	_, err := readFile(ctx, fetch.New(fetch.Options{}), addr, "file.json")
	cancelled(t, err)
}
