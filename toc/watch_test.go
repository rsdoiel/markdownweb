package toc_test

// Tests for Finder.Watch, the caller's say in whether a walk of a table of
// contents goes on. They go through Finder.Pages with a StrictRobots fetcher,
// as a crawler does, against httptest servers.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/rsdoiel/markdownweb/fetch"
	"github.com/rsdoiel/markdownweb/toc"
)

// watchSite serves outlines by path. "{base}" in a body is the server's
// address; status gives another answer for a path, and "abort" drops the
// connection. A path in neither map is a 404.
type watchSite struct {
	*httptest.Server
	mu    sync.Mutex
	asked []string
}

func newWatchSite(t *testing.T, bodies map[string]string, status map[string]int, abort string) *watchSite {
	t.Helper()
	s := &watchSite{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/robots.txt" {
			s.mu.Lock()
			s.asked = append(s.asked, r.URL.Path)
			s.mu.Unlock()
		}
		if r.URL.Path == abort {
			panic(http.ErrAbortHandler)
		}
		if code, ok := status[r.URL.Path]; ok {
			w.WriteHeader(code)
			return
		}
		body, ok := bodies[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, strings.ReplaceAll(body, "{base}", "http://"+r.Host))
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *watchSite) requests() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.asked, " ")
}

const startPath = "/.well-known/toc.opml"

func watchOutline(body ...string) string {
	return `<opml version="2.0"><head/><body>` + strings.Join(body, "") + `</body></opml>`
}

func watchPage(address string) string { return `<outline text="p" url="` + address + `"/>` }

func watchInc(address string) string {
	return `<outline text="i" type="include" url="` + address + `"/>`
}

func strictFinder() *toc.Finder {
	return toc.NewFinderWith(fetch.New(fetch.Options{Robots: true, StrictRobots: true}))
}

var errHalt = errors.New("enough")

// stopOn429 ends the walk at a 429, as a crawler does.
func stopOn429(address string, res *fetch.Result, err error) error {
	if err == nil && res.Status == 429 {
		return errHalt
	}
	return nil
}

func TestWatchStopOnTheStartingOutlineIsNotNoTableOfContents(t *testing.T) {
	for _, code := range []int{429, 503, 200} {
		site := newWatchSite(t, map[string]string{startPath: watchOutline(watchPage("/a.md"), watchInc("{base}/s.opml"))},
			map[string]int{}, "")
		if code != 200 {
			site = newWatchSite(t, nil, map[string]int{startPath: code}, "")
		}
		f := strictFinder()
		f.Watch = func(string, *fetch.Result, error) error { return errHalt }
		l, err := f.Pages(context.Background(), site.URL+startPath, toc.Limits{})
		if err != errHalt || errors.Is(err, toc.ErrNoOutline) {
			t.Fatalf("%d: err = %v, want the watcher's own", code, err)
		}
		if l == nil || l.Complete || len(l.Pages) != 0 {
			t.Fatalf("%d: listing %+v, want an empty incomplete one", code, l)
		}
		if got := site.requests(); got != startPath {
			t.Fatalf("%d: asked %q", code, got)
		}
	}
}

func TestWatchStopOnAnIncludeAsksNothingMore(t *testing.T) {
	site := newWatchSite(t, map[string]string{
		startPath: watchOutline(watchPage("/a.md"),
			`<outline text="g">`+watchInc("{base}/one.opml")+watchPage("/after-one.md")+`</outline>`,
			watchInc("{base}/two.opml"), watchPage("/b.md")),
		"/one.opml": watchOutline(watchInc("{base}/busy.opml"), watchInc("{base}/nested.opml"), watchPage("/c.md")),
	}, map[string]int{"/busy.opml": 429}, "")
	f := strictFinder()
	f.Watch = stopOn429
	l, err := f.Pages(context.Background(), site.URL+startPath, toc.Limits{Depth: 2})
	if err != errHalt || errors.Is(err, toc.ErrNoOutline) {
		t.Fatalf("err = %v, want the watcher's own", err)
	}
	if l == nil || l.Complete {
		t.Fatalf("listing %+v, want an incomplete one", l)
	}
	if len(l.Pages) != 1 || !strings.HasSuffix(l.Pages[0].URL, "/a.md") {
		t.Fatalf("pages %+v, want what was listed before the stop", l.Pages)
	}
	if got, want := site.requests(), startPath+" /one.opml /busy.opml"; got != want {
		t.Fatalf("asked %q, want %q", got, want)
	}
	if len(l.Skipped) != 1 || l.Skipped[0].Reason != toc.SkipUnavailable {
		t.Fatalf("skipped %+v", l.Skipped)
	}
}

func TestWatchStopOnAGoodOutlineDoesNotReadIt(t *testing.T) {
	site := newWatchSite(t, map[string]string{
		startPath:   watchOutline(watchInc("{base}/one.opml"), watchPage("/a.md")),
		"/one.opml": watchOutline(watchPage("/b.md"), watchInc("{base}/two.opml")),
	}, nil, "")
	f := strictFinder()
	f.Watch = func(address string, _ *fetch.Result, _ error) error {
		if strings.HasSuffix(address, "/one.opml") {
			return errHalt
		}
		return nil
	}
	l, err := f.Pages(context.Background(), site.URL+startPath, toc.Limits{Depth: 2})
	if err != errHalt || l == nil || l.Complete || len(l.Pages) != 0 || len(l.Skipped) != 0 {
		t.Fatalf("listing %+v, err %v", l, err)
	}
	if got, want := site.requests(), startPath+" /one.opml"; got != want {
		t.Fatalf("asked %q, want %q", got, want)
	}
}

func TestWatchHearsEveryRequestWithWhatTheFetcherReturned(t *testing.T) {
	site := newWatchSite(t, map[string]string{
		"/robots.txt": "User-agent: *\nDisallow: /private.opml\n",
		startPath: watchOutline(watchInc("{base}/ok.opml"), watchInc("{base}/gone.opml"),
			watchInc("{base}/private.opml"), watchInc("{base}/dropped.opml")),
		"/ok.opml": watchOutline(watchPage("/a.md")),
	}, nil, "/dropped.opml")
	f := strictFinder()
	var heard []string
	f.Watch = func(address string, res *fetch.Result, err error) error {
		what := "?"
		switch {
		case errors.Is(err, fetch.ErrForbidden):
			what = "forbidden"
		case errors.Is(err, fetch.ErrUnavailable):
			what = "unavailable"
		case err == nil:
			what = fmt.Sprint(res.Status)
		}
		heard = append(heard, strings.TrimPrefix(address, site.URL)+"="+what)
		return nil
	}
	l, err := f.Pages(context.Background(), site.URL+startPath, toc.Limits{})
	if err != nil || len(l.Pages) != 1 || !l.Complete {
		t.Fatalf("listing %+v, err %v", l, err)
	}
	want := startPath + "=200 /ok.opml=200 /gone.opml=404 /private.opml=forbidden /dropped.opml=unavailable"
	if got := strings.Join(heard, " "); got != want {
		t.Fatalf("heard %q, want %q", got, want)
	}
}

func TestWatchIsNotCalledForAnIncludeThatIsNotRequested(t *testing.T) {
	site := newWatchSite(t, map[string]string{
		startPath: watchOutline(watchInc("http://other.invalid/x.opml"), watchInc("{base}"+startPath),
			watchInc("{base}/one.opml"), watchInc("{base}/one.opml"), watchInc("{base}/over.opml")),
		"/one.opml": watchOutline(watchInc("{base}/deep.opml")),
	}, nil, "")
	f := strictFinder()
	calls := 0
	f.Watch = func(string, *fetch.Result, error) error { calls++; return nil }
	l, err := f.Pages(context.Background(), site.URL+startPath, toc.Limits{Files: 2})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2; asked %q, skipped %+v", calls, site.requests(), l.Skipped)
	}
}

func TestWithoutWatchTheWalkGoesOn(t *testing.T) {
	site := newWatchSite(t, map[string]string{
		startPath: watchOutline(watchInc("{base}/busy.opml"), watchPage("/a.md")),
	}, map[string]int{"/busy.opml": 500}, "")
	l, err := strictFinder().Pages(context.Background(), site.URL+startPath, toc.Limits{})
	if err != nil || len(l.Pages) != 1 || !l.Complete {
		t.Fatalf("listing %+v, err %v", l, err)
	}
	busy := newWatchSite(t, nil, map[string]int{startPath: 500}, "")
	l, err = strictFinder().Pages(context.Background(), busy.URL+startPath, toc.Limits{})
	if l != nil || !errors.Is(err, toc.ErrNoOutline) {
		t.Fatalf("listing %+v, err %v", l, err)
	}
}
