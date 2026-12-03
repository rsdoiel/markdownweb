package page_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rsdoiel/markdownweb/fetch"
	"github.com/rsdoiel/markdownweb/page"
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

func TestACancelledPageReadIsCancelled(t *testing.T) {
	for name, c := range map[string]struct {
		ct   string
		read func(context.Context, string) (*page.Page, error)
	}{
		"Fetch":       {"text/markdown", page.Fetch},
		"FetchReader": {"text/html", page.FetchReader},
		"FetchOther":  {"text/plain", page.FetchOther},
	} {
		t.Run(name, func(t *testing.T) {
			addr, ctx := stalled(t, c.ct)
			_, err := c.read(ctx, addr)
			cancelled(t, err)
		})
	}
}
