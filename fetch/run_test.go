package fetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"
)

// A new run reads robots.txt again and remembers no stop, and shares the pace.

// changing serves a robots.txt the test can replace, and records the paths asked.
type changing struct {
	*httptest.Server
	mu     sync.Mutex
	status int
	robots string
	asked  []string
}

func newChanging(t *testing.T, status int, robots string) *changing {
	t.Helper()
	c := &changing{status: status, robots: robots}
	c.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.asked = append(c.asked, r.URL.Path)
		if r.URL.Path == "/robots.txt" {
			w.WriteHeader(c.status)
			w.Write([]byte(c.robots))
		}
	}))
	t.Cleanup(c.Close)
	return c
}

func (c *changing) set(status int, robots string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.status, c.robots = status, robots
}

func TestANewRunReadsRobotsAgainAndKeepsThePause(t *testing.T) {
	srv := newChanging(t, 200, "")
	f, c := newTest(Options{Pause: time.Second, Robots: true})
	ctx := context.Background()
	if _, err := f.Get(ctx, srv.URL+"/a", ""); err != nil {
		t.Fatal(err)
	}
	c.sleeps = nil
	if _, err := f.NewRun().Get(ctx, srv.URL+"/b", ""); err != nil {
		t.Fatal(err)
	}
	if want := []string{"/robots.txt", "/a", "/robots.txt", "/b"}; !slices.Equal(srv.asked, want) {
		t.Errorf("asked %q", srv.asked)
	}
	if want := []time.Duration{time.Second, time.Second}; !slices.Equal(c.sleeps, want) {
		t.Errorf("waits %v", c.sleeps)
	}
}

func TestANewRunForgetsAStop(t *testing.T) {
	srv := newChanging(t, 500, "")
	f, _ := newTest(Options{Pause: time.Second, StrictRobots: true})
	ctx := context.Background()
	if _, err := f.Get(ctx, srv.URL+"/a", ""); !errors.Is(err, ErrStopped) {
		t.Fatalf("%v", err)
	}
	srv.set(200, "")
	if _, err := f.Get(ctx, srv.URL+"/a", ""); !errors.Is(err, ErrStopped) {
		t.Errorf("the first run asked again: %v", err)
	}
	if _, err := f.NewRun().Get(ctx, srv.URL+"/a", ""); err != nil {
		t.Errorf("%v", err)
	}
}

func TestANewRunWaitsACrawlDelayAnEarlierRunRead(t *testing.T) {
	srv := newChanging(t, 200, "User-agent: *\nCrawl-delay: 5\n")
	f, c := newTest(Options{Pause: time.Second, Robots: true})
	ctx := context.Background()
	if _, err := f.Get(ctx, srv.URL+"/a", ""); err != nil {
		t.Fatal(err)
	}
	c.sleeps = nil
	srv.set(200, "")
	if _, err := f.NewRun().Get(ctx, srv.URL+"/b", ""); err != nil {
		t.Fatal(err)
	}
	// the new run's robots.txt waits the delay known; what it reads replaces it
	if want := []time.Duration{5 * time.Second, time.Second}; !slices.Equal(c.sleeps, want) {
		t.Errorf("waits %v", c.sleeps)
	}
}

func TestRunsMadeAtTheSameTimeAskOneAtATime(t *testing.T) {
	b := newBusy(t)
	f := New(Options{Pause: time.Millisecond})
	together(4, func() {
		if _, err := f.NewRun().Get(context.Background(), b.URL+"/a", ""); err != nil {
			t.Error(err)
		}
	})
	if b.most != 1 {
		t.Errorf("%d requests at once", b.most)
	}
}
