package fetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// hops serves /0 .. /n-1 as redirects to the next, and /n as a page.
func hops(n int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/"))
		if i < n {
			http.Redirect(w, r, "/"+strconv.Itoa(i+1), 302)
		}
	}))
}

func TestEveryRedirectHopWaitsThePause(t *testing.T) {
	srv := hops(3)
	defer srv.Close()
	f, c := newTest(Options{Pause: time.Second})
	if _, err := f.Get(context.Background(), srv.URL+"/0", ""); err != nil {
		t.Fatal(err)
	}
	if want := []time.Duration{time.Second, time.Second, time.Second}; !slices.Equal(c.sleeps, want) {
		t.Fatalf("waits %v", c.sleeps)
	}
}

func TestARedirectToAHostAskedJustNowWaits(t *testing.T) {
	b, _ := counting("b")
	defer b.Close()
	a := redirectTo(func() string { return b.URL + "/x" })
	defer a.Close()
	f, c := newTest(Options{Pause: time.Second})
	ctx := context.Background()
	if _, err := f.Get(ctx, b.URL, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Get(ctx, a.URL, ""); err != nil {
		t.Fatal(err)
	}
	if c.total() != time.Second {
		t.Fatalf("waits %v", c.sleeps)
	}
}

func TestARedirectOfRobotsTxtWaitsThePause(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.Redirect(w, r, "/real-robots.txt", 302)
		}
	}))
	defer srv.Close()
	f, c := newTest(Options{Pause: time.Second, Robots: true})
	if _, err := f.Get(context.Background(), srv.URL+"/a", ""); err != nil {
		t.Fatal(err)
	}
	if want := []time.Duration{time.Second, time.Second}; !slices.Equal(c.sleeps, want) {
		t.Fatalf("waits %v", c.sleeps)
	}
}

// busy serves slowly and records how many requests it held at once.
type busy struct {
	*httptest.Server
	mu          sync.Mutex
	now, most   int
	robotsReads int
}

func newBusy(t *testing.T) *busy {
	b := &busy{}
	b.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		b.now++
		b.most = max(b.most, b.now)
		if r.URL.Path == "/robots.txt" {
			b.robotsReads++
		}
		b.mu.Unlock()
		time.Sleep(15 * time.Millisecond)
		w.Write([]byte("page")) // the body is sent while the request still counts
		w.(http.Flusher).Flush()
		time.Sleep(5 * time.Millisecond)
		b.mu.Lock()
		b.now--
		b.mu.Unlock()
	}))
	t.Cleanup(b.Close)
	return b
}

func together(n int, fn func()) {
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() { defer wg.Done(); fn() }()
	}
	wg.Wait()
}

func TestRequestsToOneHostAreTakenOneAtATime(t *testing.T) {
	b := newBusy(t)
	f, c := newTest(Options{Pause: time.Second, Robots: true})
	together(5, func() {
		if _, err := f.Get(context.Background(), b.URL+"/a", ""); err != nil {
			t.Error(err)
		}
	})
	if b.most != 1 || b.robotsReads != 1 {
		t.Errorf("%d at once, robots.txt read %d times", b.most, b.robotsReads)
	}
	if c.total() != 5*time.Second {
		t.Errorf("waits %v", c.sleeps)
	}
}

func TestWithNoPauseRequestsMayOverlapAndRobotsIsStillReadOnce(t *testing.T) {
	b := newBusy(t)
	f, _ := newTest(Options{Robots: true})
	together(5, func() { f.Get(context.Background(), b.URL+"/a", "") })
	if b.most < 2 || b.robotsReads != 1 {
		t.Errorf("%d at once, robots.txt read %d times", b.most, b.robotsReads)
	}
}

func TestTwoHostsDoNotWaitForEachOther(t *testing.T) {
	arrived := make(chan struct{}, 2)
	release := make(chan struct{})
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		<-release
	})
	a, b := httptest.NewServer(h), httptest.NewServer(h)
	defer a.Close()
	defer b.Close()
	f, _ := newTest(Options{Pause: time.Second})
	done := make(chan error, 2)
	for _, u := range []string{a.URL, b.URL} {
		go func() { _, err := f.Get(context.Background(), u, ""); done <- err }()
	}
	for range 2 {
		select {
		case <-arrived:
		case <-time.After(5 * time.Second):
			t.Error("the second host waited for the first")
		}
	}
	close(release)
	<-done
	<-done
}

func TestCrossingRedirectsDoNotDeadlock(t *testing.T) {
	var a, b *httptest.Server
	handler := func(other func() string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/go" {
				time.Sleep(10 * time.Millisecond)
				http.Redirect(w, r, other()+"/end", 302)
			}
		})
	}
	a = httptest.NewServer(handler(func() string { return b.URL }))
	b = httptest.NewServer(handler(func() string { return a.URL }))
	defer a.Close()
	defer b.Close()
	f, _ := newTest(Options{Pause: time.Second, Robots: true, Timeout: 5 * time.Second})
	done := make(chan struct{})
	go func() {
		defer close(done)
		var wg sync.WaitGroup
		for _, u := range []string{a.URL, b.URL, a.URL, b.URL} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := f.Get(context.Background(), u+"/go", ""); err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("deadlock")
	}
}

func TestOpenDoesNotHoldTheHostWhileTheCallerReadsTheBody(t *testing.T) {
	srv, _ := counting("page")
	defer srv.Close()
	f, _ := newTest(Options{Pause: time.Second})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := f.Open(ctx, srv.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if _, err := f.Get(ctx, srv.URL, ""); err != nil {
		t.Fatalf("a second request while the first body is open: %v", err)
	}
}

func TestCancelWhileWaitingForTheHost(t *testing.T) {
	arrived := make(chan struct{}, 4)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		<-release
	}))
	defer srv.Close()
	f, _ := newTest(Options{Pause: time.Second})
	first := make(chan error, 1)
	go func() { _, err := f.Get(context.Background(), srv.URL, ""); first <- err }()
	<-arrived
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := f.Get(ctx, srv.URL, "")
	close(release)
	<-first
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, ErrUnavailable) || len(arrived) != 0 {
		t.Fatalf("err %v, further requests %d", err, len(arrived))
	}
}

func TestCancelDuringThePause(t *testing.T) {
	srv, n := counting("page")
	defer srv.Close()
	f := New(Options{Pause: 20 * time.Second})
	if _, err := f.Get(context.Background(), srv.URL, ""); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := f.Get(ctx, srv.URL, "")
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second || *n != 1 {
		t.Fatalf("err %v after %s, %d requests", err, time.Since(start), *n)
	}
}
