package toc

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// A site root reached through a symbolic link is a site root like any other:
// on macOS every temporary folder is one. The paths given back are under the
// root as the caller gave it.

// linkTo makes a symbolic link to dir and returns it.
func linkTo(t *testing.T, dir string) string {
	t.Helper()
	link := filepath.Join(localSite(t, nil), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip("no symlinks here")
	}
	return link
}

func linkedSite(t *testing.T) string {
	t.Helper()
	return linkTo(t, localSite(t, map[string]string{
		".well-known/toc.opml":      outline(pg("Home", pub+"/index.md"), inc("Blog", pub+"/blog/.well-known/toc.opml")),
		"blog/.well-known/toc.opml": outline(pg("A", pub+"/blog/a.md"), pg("B", pub+"/blog/b.md")),
		"index.md":                  "x",
		"blog/a.md":                 "x",
		"blog/b.md":                 "x",
	}))
}

func TestPagesLocalReadsARootReachedThroughALink(t *testing.T) {
	root := linkedSite(t)
	l, err := NewFinder().PagesLocal(context.Background(), root, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{pub + "/index.md", pub + "/blog/a.md", pub + "/blog/b.md"}; !sameList(urlsOf(l), want) {
		t.Fatalf("%v %v", urlsOf(l), l.Skipped)
	}
	if l.Pages[0].Path != filepath.Join(root, "index.md") || l.Pages[1].Path != filepath.Join(root, "blog", "a.md") {
		t.Errorf("paths: %+v", l.Pages)
	}
	if l.Pages[1].TOC != filepath.Join(root, "blog", ".well-known", "toc.opml") {
		t.Errorf("TOC %q", l.Pages[1].TOC)
	}
	if !l.Complete || len(l.Skipped) != 0 {
		t.Errorf("%v %v", l.Complete, l.Skipped)
	}
}

func TestPagesLocalThroughALinkStillDoesNotLeaveTheRoot(t *testing.T) {
	outside := localSite(t, map[string]string{"secret.md": "secret"})
	real := localSite(t, map[string]string{".well-known/toc.opml": outline(pg("Leak", pub+"/leak.md"))})
	if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(real, "leak.md")); err != nil {
		t.Skip("no symlinks here")
	}
	l, err := NewFinder().PagesLocal(context.Background(), linkTo(t, real), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Pages) != 1 || l.Pages[0].Path != "" || skipReasons(l)[pub+"/leak.md"] != SkipMissing {
		t.Errorf("a link out of the root is no file: %+v %v", l.Pages, l.Skipped)
	}
}

func TestPagesLocalThroughALinkStillFindsAnIncludeLoop(t *testing.T) {
	root := linkTo(t, localSite(t, map[string]string{
		".well-known/toc.opml": outline(pg("Home", pub+"/index.md"), inc("Again", pub+"/.well-known/toc.opml")),
		"index.md":             "x",
	}))
	l, err := NewFinder().PagesLocal(context.Background(), root, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Pages) != 1 || skipReasons(l)[pub+"/.well-known/toc.opml"] != SkipLoop {
		t.Errorf("%+v %v", l.Pages, l.Skipped)
	}
}

// a.md is in an included outline of two, so b.md is on both sides of it.
func TestLookupLocalReadsARootReachedThroughALink(t *testing.T) {
	root := linkedSite(t)
	r := NewFinder().LookupLocal(context.Background(), root, filepath.Join(root, "blog", "a.md"))
	if !r.Found || r.Prev != filepath.Join(root, "blog", "b.md") || r.Next != filepath.Join(root, "blog", "b.md") {
		t.Errorf("%+v", r)
	}
	if r.TOC != filepath.Join(root, ".well-known", "toc.opml") {
		t.Errorf("TOC %q", r.TOC)
	}
}
