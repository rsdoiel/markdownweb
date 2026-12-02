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

// answering serves robots.txt with the statuses of answers in turn (the last
// repeats), with retryAfter on 429 and 503; other paths answer page.
type answering struct {
	*httptest.Server
	mu         sync.Mutex
	answers    []int
	retryAfter string
	page       int
	asked      []string
}

func newAnswering(t *testing.T, retryAfter string, answers ...int) *answering {
	a := &answering{answers: answers, retryAfter: retryAfter, page: 200}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.asked = append(a.asked, r.URL.Path)
		status := a.page
		if r.URL.Path == "/robots.txt" {
			status = a.answers[0]
			if len(a.answers) > 1 {
				a.answers = a.answers[1:]
			}
		}
		if (status == 429 || status == 503) && a.retryAfter != "" {
			w.Header().Set("Retry-After", a.retryAfter)
		}
		w.WriteHeader(status)
		if r.URL.Path == "/robots.txt" && status == 200 {
			w.Write([]byte("User-agent: *\nDisallow: /private\n"))
		}
	}))
	t.Cleanup(a.Close)
	return a
}

func wantStop(t *testing.T, err error, status int) {
	t.Helper()
	var s *StopError
	if !errors.As(err, &s) || !errors.Is(err, ErrStopped) || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err %v is not a stop", err)
	}
	if s.Status != status {
		t.Fatalf("status %d, want %d", s.Status, status)
	}
}

func TestStrictRobotsNoFileMeansNoRules(t *testing.T) {
	for _, status := range []int{403, 404, 410} {
		a := newAnswering(t, "", status)
		f, _ := newTest(Options{Robots: true, StrictRobots: true})
		if _, err := f.Get(context.Background(), a.URL+"/private", ""); err != nil {
			t.Errorf("%d: %v", status, err)
		}
		if r, err := f.Rules(context.Background(), a.URL); err != nil || r.Found || r.AllForbidden {
			t.Errorf("%d: %+v %v", status, r, err)
		}
	}
}

func TestStrictRobotsAFileIsObeyed(t *testing.T) {
	a := newAnswering(t, "", 200)
	f, _ := newTest(Options{Robots: true, StrictRobots: true})
	if _, err := f.Get(context.Background(), a.URL+"/private", ""); !errors.Is(err, ErrForbidden) || errors.Is(err, ErrStopped) {
		t.Fatalf("err %v", err)
	}
}

func TestStrictRobotsOtherAnswersStopEveryRequest(t *testing.T) {
	for _, status := range []int{400, 401, 402, 405, 406, 407, 408, 418, 421, 429, 451, 500, 501, 502, 503, 504, 300} {
		a := newAnswering(t, "", status)
		f, _ := newTest(Options{Robots: true, StrictRobots: true})
		ctx := context.Background()
		_, err := f.Get(ctx, a.URL+"/a", "")
		wantStop(t, err, status)
		_, err = f.Do(ctx, a.URL+"/b", Request{SkipRobots: true})
		wantStop(t, err, status)
		_, err = f.Open(ctx, a.URL+"/c", "")
		wantStop(t, err, status)
		_, err = f.Rules(ctx, a.URL)
		wantStop(t, err, status)
		if !slices.Equal(a.asked, []string{"/robots.txt"}) {
			t.Errorf("%d: asked %q", status, a.asked)
		}
		if !strings.Contains(err.Error(), "robots.txt answered HTTP "+strconv.Itoa(status)) {
			t.Errorf("message %q", err)
		}
	}
}

func TestStrictRobotsStopsWithRobotsOffAndForAnExemptFirstRequest(t *testing.T) {
	a := newAnswering(t, "", 500)
	f, _ := newTest(Options{StrictRobots: true})
	_, err := f.Get(context.Background(), a.URL+"/a", "")
	wantStop(t, err, 500)
	b := newAnswering(t, "", 401)
	g, _ := newTest(Options{Robots: true, StrictRobots: true})
	_, err = g.Do(context.Background(), b.URL+"/a", Request{SkipRobots: true})
	wantStop(t, err, 401)
	if !slices.Equal(b.asked, []string{"/robots.txt"}) {
		t.Errorf("asked %q", b.asked)
	}
	c := newAnswering(t, "", 200)
	h, _ := newTest(Options{StrictRobots: true})
	if _, err := h.Get(context.Background(), c.URL+"/private", ""); err != nil {
		t.Errorf("robots off: the rules are not obeyed: %v", err)
	}
}

func TestStrictRobotsRetriesA429Or503OnceWhenToldWhen(t *testing.T) {
	for _, status := range []int{429, 503} {
		a := newAnswering(t, "7", status, 404)
		f, c := newTest(Options{Robots: true, StrictRobots: true})
		if _, err := f.Get(context.Background(), a.URL+"/a", ""); err != nil {
			t.Fatalf("%d: %v", status, err)
		}
		if c.total() != 7*time.Second || !slices.Equal(a.asked, []string{"/robots.txt", "/robots.txt", "/a"}) {
			t.Errorf("%d: waits %v asked %q", status, c.sleeps, a.asked)
		}
		b := newAnswering(t, "7", status)
		g, _ := newTest(Options{Robots: true, StrictRobots: true})
		_, err := g.Get(context.Background(), b.URL+"/a", "")
		wantStop(t, err, status)
		if len(b.asked) != 2 {
			t.Errorf("%d: asked %q", status, b.asked)
		}
		d := newAnswering(t, "3600", status)
		h, c2 := newTest(Options{Robots: true, StrictRobots: true})
		_, err = h.Get(context.Background(), d.URL+"/a", "")
		wantStop(t, err, status)
		if len(d.asked) != 1 || c2.total() != 0 {
			t.Errorf("%d: asked %q waits %v", status, d.asked, c2.sleeps)
		}
	}
}

func TestStrictRobotsNoAnswerIsAStop(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	f, _ := newTest(Options{StrictRobots: true})
	_, err := f.Get(context.Background(), srv.URL, "")
	wantStop(t, err, 0)
}

func TestStrictAPageThatAsksTooLongAWaitCarriesItsStatus(t *testing.T) {
	a := newAnswering(t, "3600", 404)
	a.page = 429
	f, _ := newTest(Options{StrictRobots: true})
	_, err := f.Get(context.Background(), a.URL+"/a", "")
	wantStop(t, err, 429)
}

func TestWithoutStrictRobotsNothingChanges(t *testing.T) {
	for _, status := range []int{401, 408, 429} {
		a := newAnswering(t, "7", status)
		f, _ := newTest(Options{Robots: true})
		if _, err := f.Get(context.Background(), a.URL+"/a", ""); err != nil {
			t.Errorf("%d: %v", status, err)
		}
		if len(a.asked) != 2 {
			t.Errorf("%d: asked %q", status, a.asked)
		}
	}
	b := newAnswering(t, "", 500)
	g, _ := newTest(Options{Robots: true})
	if _, err := g.Get(context.Background(), b.URL+"/a", ""); !errors.Is(err, ErrForbidden) {
		t.Errorf("500: %v", err)
	}
}

func TestStrictRobotsTooManyRedirectsIsAStopWithAPlainMessage(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, srv.URL+"/robots.txt", 302)
	}))
	defer srv.Close()
	f, _ := newTest(Options{StrictRobots: true})
	_, err := f.Get(context.Background(), srv.URL+"/a", "")
	wantStop(t, err, 0)
	if m := err.Error(); !strings.Contains(m, "redirects") || strings.Count(m, "server unavailable") != 1 {
		t.Errorf("message %q", m)
	}
}

func TestStrictRobotsOfARedirectTargetStopsBeforeItIsAsked(t *testing.T) {
	b := newAnswering(t, "", 500)
	a := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, b.URL+"/x", 302)
	}))
	defer a.Close()
	f, _ := newTest(Options{StrictRobots: true})
	_, err := f.Get(context.Background(), a.URL+"/a", "")
	var s *StopError
	if !errors.As(err, &s) || s.Status != 500 || !slices.Equal(b.asked, []string{"/robots.txt"}) {
		t.Fatalf("err %v, asked %q", err, b.asked)
	}
}
