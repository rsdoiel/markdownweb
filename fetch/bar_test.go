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

// A barred host is asked nothing more in a run, redirects included.

// recording serves a host that records what it is asked. redirect maps a path
// to where it redirects; other paths answer 200, robots.txt 404.
type recording struct {
	*httptest.Server
	mu       sync.Mutex
	redirect map[string]string
	asked    []string
}

func newRecording(t *testing.T) *recording {
	t.Helper()
	s := &recording{redirect: map[string]string{}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.asked = append(s.asked, r.URL.Path)
		if to, ok := s.redirect[r.URL.Path]; ok {
			http.Redirect(w, r, to, http.StatusFound)
			return
		}
		if r.URL.Path == "/robots.txt" {
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *recording) paths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.asked)
}

func (s *recording) send(path, to string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.redirect[path] = to
}

func bar(t *testing.T, f *Fetcher, href string) {
	t.Helper()
	if err := f.Bar(href); err != nil {
		t.Fatal(err)
	}
}

func wantBarred(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, ErrBarred) || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err %v is not a bar", err)
	}
}

var barOptions = []struct {
	name string
	o    Options
}{
	{"plain", Options{}},
	{"robots", Options{Robots: true}},
	{"strict", Options{Robots: true, StrictRobots: true}},
	{"strict, robots off", Options{StrictRobots: true}},
}

func TestABarredHostIsAskedNothing(t *testing.T) {
	for _, c := range barOptions {
		t.Run(c.name, func(t *testing.T) {
			s := newRecording(t)
			f, _ := newTest(c.o)
			bar(t, f, s.URL+"/anything")
			ctx := context.Background()
			_, err := f.Get(ctx, s.URL+"/a", "")
			wantBarred(t, err)
			if errors.Is(err, ErrStopped) {
				t.Errorf("a bar is the caller's choice, not the site's answer: %v", err)
			}
			_, err = f.Do(ctx, s.URL+"/b", Request{SkipRobots: true})
			wantBarred(t, err)
			_, err = f.Open(ctx, s.URL+"/c", "")
			wantBarred(t, err)
			_, err = f.Rules(ctx, s.URL+"/")
			wantBarred(t, err)
			if got := s.paths(); len(got) != 0 {
				t.Errorf("asked %q", got)
			}
		})
	}
}

func TestAHostBarredAfterItWasReadIsAskedNothingMore(t *testing.T) {
	s := newRecording(t)
	f, _ := newTest(Options{Robots: true, StrictRobots: true})
	ctx := context.Background()
	if _, err := f.Get(ctx, s.URL+"/a", ""); err != nil {
		t.Fatal(err)
	}
	bar(t, f, s.URL)
	_, err := f.Get(ctx, s.URL+"/b", "")
	wantBarred(t, err)
	if got, want := s.paths(), []string{"/robots.txt", "/a"}; !slices.Equal(got, want) {
		t.Errorf("asked %q", got)
	}
}

func TestARedirectOntoABarredHostIsNotFollowed(t *testing.T) {
	for _, c := range barOptions {
		t.Run(c.name, func(t *testing.T) {
			a, b := newRecording(t), newRecording(t)
			a.send("/go", b.URL+"/after")
			f, _ := newTest(c.o)
			bar(t, f, b.URL)
			_, err := f.Get(context.Background(), a.URL+"/go", "")
			wantBarred(t, err)
			if got := b.paths(); len(got) != 0 {
				t.Errorf("the barred host was asked %q", got)
			}
			if got := a.paths(); !slices.Contains(got, "/go") {
				t.Errorf("the other host was asked %q", got)
			}
			if _, err := f.Get(context.Background(), a.URL+"/on", ""); err != nil {
				t.Errorf("the other host: %v", err)
			}
		})
	}
}

func TestARobotsRedirectOntoABarredHostIsNotFollowed(t *testing.T) {
	a, b := newRecording(t), newRecording(t)
	a.send("/robots.txt", b.URL+"/robots.txt")
	f, _ := newTest(Options{Robots: true, StrictRobots: true})
	bar(t, f, b.URL)
	_, err := f.Get(context.Background(), a.URL+"/page", "")
	wantBarred(t, err)
	if !errors.Is(err, ErrStopped) {
		t.Errorf("rules that cannot be read end the host's run: %v", err)
	}
	if got := b.paths(); len(got) != 0 {
		t.Errorf("the barred host was asked %q", got)
	}
	if got, want := a.paths(), []string{"/robots.txt"}; !slices.Equal(got, want) {
		t.Errorf("asked %q", got)
	}
}

func TestABarMadeDuringAWaitStopsTheWaitingRequest(t *testing.T) {
	t.Run("pause", func(t *testing.T) {
		s := newRecording(t)
		var f *Fetcher
		on := false
		f = New(Options{Pause: time.Second, Sleep: func(time.Duration) {
			if on {
				f.Bar(s.URL)
			}
		}})
		if _, err := f.Get(context.Background(), s.URL+"/a", ""); err != nil {
			t.Fatal(err)
		}
		on = true
		_, err := f.Get(context.Background(), s.URL+"/b", "")
		wantBarred(t, err)
		if got, want := s.paths(), []string{"/a"}; !slices.Equal(got, want) {
			t.Errorf("asked %q", got)
		}
	})
	t.Run("retry-after", func(t *testing.T) {
		var mu sync.Mutex
		n := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			n++
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(429)
		}))
		defer srv.Close()
		var f *Fetcher
		f = New(Options{Sleep: func(time.Duration) { f.Bar(srv.URL) }})
		_, err := f.Get(context.Background(), srv.URL+"/a", "")
		wantBarred(t, err)
		mu.Lock()
		defer mu.Unlock()
		if n != 1 {
			t.Errorf("%d requests", n)
		}
	})
}

func TestANewRunForgetsABar(t *testing.T) {
	s := newRecording(t)
	f, _ := newTest(Options{Robots: true})
	ctx := context.Background()
	bar(t, f, s.URL)
	if _, err := f.NewRun().Get(ctx, s.URL+"/a", ""); err != nil {
		t.Fatal(err)
	}
	_, err := f.Get(ctx, s.URL+"/b", "")
	wantBarred(t, err)
}

func TestABarNamesAHostWhateverTheSpelling(t *testing.T) {
	// nothing is sent: a bar is checked before any request, so no server is needed
	f, _ := newTest(Options{})
	bar(t, f, "https://Example.Invalid:443/some/page")
	for _, href := range []string{"https://example.invalid/", "http://EXAMPLE.invalid:80/x", "http://example.invalid/y"} {
		_, err := f.Get(context.Background(), href, "")
		if !errors.Is(err, ErrBarred) {
			t.Errorf("%s: %v", href, err)
		}
	}
	for _, href := range []string{"", "example.invalid", "file:///etc/hosts"} {
		if err := f.Bar(href); !errors.Is(err, ErrData) {
			t.Errorf("Bar(%q): %v", href, err)
		}
	}
}
