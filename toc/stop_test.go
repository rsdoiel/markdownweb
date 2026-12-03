package toc_test

// A 429 or 503 ends a walk of tables of contents: nothing more is asked of a
// site that is saying it has had enough.

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/rsdoiel/markdownweb/fetch"
	"github.com/rsdoiel/markdownweb/toc"
)

var busyStatuses = []int{http.StatusTooManyRequests, http.StatusServiceUnavailable}

func TestPagesWithoutAWatchEndsAtABusyInclude(t *testing.T) {
	for _, code := range busyStatuses {
		site := newWatchSite(t, map[string]string{
			startPath: watchOutline(watchPage("/a.md"), watchInc("{base}/busy.opml"), watchInc("{base}/next.opml"), watchPage("/b.md")),
		}, map[string]int{"/busy.opml": code}, "")
		l, err := toc.NewFinder().Pages(context.Background(), site.URL+startPath, toc.Limits{})
		var stop *fetch.StopError
		if !errors.As(err, &stop) || stop.Status != code || !errors.Is(err, fetch.ErrStopped) || errors.Is(err, toc.ErrNoOutline) {
			t.Errorf("%d: err %v", code, err)
		}
		if l == nil || l.Complete || len(l.Pages) != 1 {
			t.Errorf("%d: listing %+v", code, l)
		}
		if got := site.requests(); got != startPath+" /busy.opml" {
			t.Errorf("%d: asked %q", code, got)
		}
	}
}

func TestPagesWithoutAWatchSaysABusyStartIsNotNoTableOfContents(t *testing.T) {
	site := newWatchSite(t, nil, map[string]int{startPath: 503}, "")
	_, err := toc.NewFinder().Pages(context.Background(), site.URL+startPath, toc.Limits{})
	if !errors.Is(err, fetch.ErrStopped) || errors.Is(err, toc.ErrNoOutline) {
		t.Errorf("err %v", err)
	}
}

// With a Watch the caller decides, as before.
func TestPagesWithAWatchThatGoesOnGoesOn(t *testing.T) {
	site := newWatchSite(t, map[string]string{
		startPath: watchOutline(watchInc("{base}/busy.opml"), watchPage("/a.md")),
	}, map[string]int{"/busy.opml": 429}, "")
	f := toc.NewFinder()
	f.Watch = func(string, *fetch.Result, error) error { return nil }
	l, err := f.Pages(context.Background(), site.URL+startPath, toc.Limits{})
	if err != nil || len(l.Pages) != 1 || !l.Complete {
		t.Errorf("listing %+v, err %v", l, err)
	}
}

func TestLookupEndsAtABusyOutline(t *testing.T) {
	for _, code := range busyStatuses {
		for name, c := range map[string]struct {
			busy, asked string
		}{
			"the root":   {startPath, startPath},
			"an include": {"/busy.opml", startPath + " /busy.opml"},
		} {
			site := newWatchSite(t, map[string]string{
				startPath: watchOutline(watchInc("{base}/busy.opml"), watchInc("{base}/next.opml"), watchPage("{base}/x/y/a.md")),
			}, map[string]int{c.busy: code}, "")
			r := toc.NewFinder().Lookup(context.Background(), site.URL+"/x/y/a.md")
			if r.Found || !errors.Is(r.Err, fetch.ErrStopped) {
				t.Errorf("%d %s: %+v", code, name, r)
			}
			if got := site.requests(); got != c.asked {
				t.Errorf("%d %s: asked %q", code, name, got)
			}
		}
	}
}

// What stopped a lookup is not remembered as a missing file: a later lookup
// asks it again, once.
func TestALaterLookupAsksTheBusyOutlineAgainAndNothingElseTwice(t *testing.T) {
	status := map[string]int{"/busy.opml": 429}
	site := newWatchSite(t, map[string]string{
		startPath:    watchOutline(watchInc("{base}/ok.opml"), watchInc("{base}/busy.opml")),
		"/ok.opml":   watchOutline(watchPage("{base}/a.md"), watchPage("{base}/b.md")),
		"/busy.opml": watchOutline(),
	}, status, "")
	f := toc.NewFinder()
	f.Lookup(context.Background(), site.URL+"/a.md")
	delete(status, "/busy.opml") // no request is in flight
	r := f.Lookup(context.Background(), site.URL+"/a.md")
	if !r.Found || r.Err != nil {
		t.Errorf("%+v", r)
	}
	if got, want := site.requests(), startPath+" /ok.opml /busy.opml "+startPath+" /busy.opml"; got != want {
		t.Errorf("asked %q, want %q", got, want)
	}
}

func TestMirrorsEndsAtABusyAnswerAndAsksAgainLater(t *testing.T) {
	status := map[string]int{"/.well-known/bonbon.json": 429}
	site := newWatchSite(t, map[string]string{
		startPath:                    watchOutline(watchInc("{base}/blog/.well-known/toc.opml")),
		"/blog/.well-known/toc.opml": watchOutline(),
		"/.well-known/bonbon.json":   `{"urlMirrorOf":"http://original.example/"}`,
	}, status, "")
	f := toc.NewFinder()
	if m := f.Mirrors(context.Background(), site.URL+"/a.md"); len(m) != 0 {
		t.Errorf("mirrors %v", m)
	}
	first := startPath + " /blog/.well-known/toc.opml /.well-known/bonbon.json"
	if got := site.requests(); got != first {
		t.Errorf("asked %q", got)
	}
	delete(status, "/.well-known/bonbon.json")
	if m := f.Mirrors(context.Background(), site.URL+"/a.md"); len(m) != 1 {
		t.Errorf("a later call: %v", m)
	}
}
