package toc

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/rsdoiel/markdownweb/debuglog"
	"github.com/rsdoiel/markdownweb/fetch"
	"github.com/rsdoiel/markdownweb/page"
)

const (
	// maxTOC caps one table of contents. Dave Winer's, with 3,500 entries, is 456 KB.
	maxTOC = 8 << 20
	// maxProbes is how many folders above a page are tried for a table of contents.
	maxProbes = 6
	// maxIncludeDepth and maxFetches bound the includes followed for one lookup.
	maxIncludeDepth = 3
	maxFetches      = 12
)

// accept is what is asked for, as BonBon asks (text/x-opml) plus plain XML.
const accept = "text/x-opml, application/xml;q=0.9, text/xml;q=0.9, */*;q=0.1"

/** Result is the answer to Lookup.
 *
 * Fields:
 *   Prev, Next (string) — the page before and after, absolute; "" for none
 *   Before, After ([]string) — every candidate for Prev and for Next in the
 *     order BonBon tries them (Doc.Stops), for a caller that checks that one
 *     answers; Prev and Next are their first
 *   TOC (string) — the table of contents that listed the page
 *   Found (bool) — some table of contents lists the page
 *   Err (error) — the lookup was ended by a site that said to stop (a 429 or
 *     503, or a stop of the fetcher); it matches fetch.ErrStopped
 *
 * Example:
 *   r := toc.NewFinder().Lookup(ctx, "https://example.org/a.html")
 *   if r.Found { fmt.Println(r.Prev, r.Next) }
 */
type Result struct {
	Prev, Next string   // the page before and after, absolute; "" for none
	TOC        string   // the table of contents that listed the page
	Found      bool     // some table of contents lists the page
	Before     []string // candidates for Prev, nearest first (Stops)
	After      []string
	Err        error // a site said to stop; matches fetch.ErrStopped
}

type fetched struct {
	doc  *Doc
	incs []string // the include outlines the file named, kept because Splice removes them from doc
}

/** Finder finds the table of contents that covers a page and remembers what it
 * has fetched, a miss as well as a hit, so the cost of reading a site's table
 * of contents is paid once per site in a session. Make one with NewFinder.
 *
 * Example:
 *   f := toc.NewFinder()
 *   r := f.Lookup(ctx, "https://example.org/blog/a.html")
 */
type Finder struct {
	/** Watch, when set, is told what came of every outline request Pages makes,
	 * the starting one and each include: the address asked, and what the
	 * fetcher returned (res is nil with an error). A non-nil answer ends the
	 * walk: nothing more is requested, and Pages returns that error as it is,
	 * with the pages listed so far and Complete false. It is not called for an
	 * include that is not requested (another host, a loop, a repeat, a limit),
	 * nor by Lookup, Includes or PagesLocal. Set it before the walk starts.
	 *
	 * Parameters:
	 *   address (string)    — the outline that was asked for
	 *   res (*fetch.Result) — the answer, nil with an error
	 *   err (error)         — the fetcher's error
	 *
	 * Returns:
	 *   error — nil to go on, anything else to end the walk
	 *
	 * Example:
	 *   f.Watch = func(address string, res *fetch.Result, err error) error {
	 *       if err == nil && res.Status == 429 { return fetch.ErrStopped }
	 *       return nil
	 *   }
	 */
	Watch func(address string, res *fetch.Result, err error) error

	fetcher *fetch.Fetcher // nil: whatever page.Fetcher() is at the time of each request
	mu      sync.Mutex
	cache   map[string]*fetched
	mirrors map[string]string // bonbon.json address to its urlMirrorOf, "" for none
}

/** NewFinder returns a Finder with its own cache.
 *
 * Example:
 *   f := toc.NewFinder()
 *   r := f.Lookup(ctx, "https://example.org/blog/2026/11/19/a.html")
 */
func NewFinder() *Finder {
	return &Finder{cache: map[string]*fetched{}, mirrors: map[string]string{}}
}

/** NewFinderWith returns a Finder that reads every outline through f, so a
 * crawler's own pause, User-Agent and robots.txt choice apply to table of
 * contents reads and not only to page reads.
 *
 * Parameters:
 *   f (*fetch.Fetcher) — the fetcher to use; nil is the same as NewFinder
 *
 * Returns:
 *   *Finder — a Finder with its own cache
 *
 * Example:
 *   f := toc.NewFinderWith(fetch.New(fetch.Options{UserAgent: "cmarkfind/0.1", Robots: true}))
 *   l, err := f.Pages(ctx, "https://example.org/.well-known/toc.opml", toc.Limits{})
 */
func NewFinderWith(f *fetch.Fetcher) *Finder {
	n := NewFinder()
	n.fetcher = f
	return n
}

// fx is the fetcher in use: the one given, or the package's current one, read
// at the time so a program that installs its fetcher after making a Finder
// still gets it.
func (f *Finder) fx() *fetch.Fetcher {
	if f.fetcher != nil {
		return f.fetcher
	}
	return page.Fetcher()
}

// candidates lists the addresses a table of contents for the page may be at:
// the site root first, as BonBon asks it and nothing nearer, then
// <folder>/.well-known/toc.opml for each folder from the page's up to, but not
// including, the root, nearest first, at most maxProbes addresses in all. A
// root that lists the page ends the lookup, so a page in a folder not seen
// before costs no request once the root's answer is remembered.
func candidates(page string) []string {
	u, err := url.Parse(page)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil
	}
	base := u.Scheme + "://" + u.Host
	out := []string{base + "/" + FileName}
	dir := path.Dir(u.Path)
	for dir != "/" && dir != "." && dir != "" && len(out) < maxProbes {
		out = append(out, base+strings.TrimRight(dir, "/")+"/"+FileName)
		dir = path.Dir(dir)
	}
	return out
}

/** Lookup finds the table of contents that lists page and returns the pages
 * before and after it (see the package comment for the rule). It tries the
 * site root first, then the folders above the page, nearest first, and takes
 * the first table of contents that lists the page, and merges the outlines it includes from the same host.
 * A site with no table of contents, a file that is not an outline, a page that
 * is not listed: all give Found false, not an error. A 429 or 503 for any
 * outline ends the lookup, with nothing more asked, and is in Result.Err; it is
 * not remembered, so a later Lookup asks that address again.
 *
 * Parameters:
 *   ctx (context.Context) — cancellation, and the debug logger
 *   page (string) — the address of the page being shown
 *
 * Returns:
 *   Result — the neighbours and where they came from
 *
 * Example:
 *   r := finder.Lookup(ctx, view.Page.URL)
 *   if r.Found && r.Next != "" { open(r.Next) }
 */
func (f *Finder) Lookup(ctx context.Context, page string) Result {
	log := debuglog.FromContext(ctx)
	cands := candidates(page)
	var res Result
	probes := 0
	for _, c := range cands {
		probes++
		budget := maxFetches
		doc, stop := f.get(ctx, c, map[string]bool{}, 0, &budget)
		if stop != nil {
			res.Err = stop
			break
		}
		if doc == nil {
			continue
		}
		if before, after, ok := doc.Stops(page); ok {
			res = Result{Prev: firstOf(before), Next: firstOf(after), Before: before, After: after, TOC: c, Found: true}
			break
		}
	}
	log.Event("toc.lookup", "page", page, "toc", res.TOC, "found", res.Found, "prev", res.Prev, "next", res.Next, "probes", probes)
	return res
}

// get returns the outline at address with its same-host includes merged, or
// nil when there is none. What is fetched is cached, failures too.
// A site that says to stop is the exception: the error says why, and neither
// that answer nor an outline whose includes it left unread is cached.
func (f *Finder) get(ctx context.Context, address string, inProgress map[string]bool, depth int, budget *int) (*Doc, error) {
	f.mu.Lock()
	if c, ok := f.cache[address]; ok {
		f.mu.Unlock()
		return c.doc, nil
	}
	f.mu.Unlock()
	if inProgress[address] || *budget <= 0 {
		return nil, nil // an include loop, or too many fetches for one lookup
	}
	*budget--
	inProgress[address] = true
	defer delete(inProgress, address)

	doc, stop := f.fetch(ctx, address)
	if stop != nil {
		return nil, stop
	}
	var incs []string
	if doc != nil {
		incs = doc.Includes()
	}
	if doc != nil && depth < maxIncludeDepth {
		base, _ := url.Parse(address)
		for _, inc := range doc.Includes() {
			u, err := url.Parse(inc)
			if err != nil || base == nil || u.Host != base.Host || u.Scheme != base.Scheme {
				continue // an include on another host is not followed
			}
			child, stop := f.get(ctx, inc, inProgress, depth+1, budget)
			if stop != nil {
				return nil, stop
			}
			if child != nil {
				doc.Splice(inc, child)
			}
		}
	}
	f.mu.Lock()
	f.cache[address] = &fetched{doc: doc, incs: incs}
	f.mu.Unlock()
	return doc, nil
}

// fetch reads and parses one table of contents; nil for any failure, with an
// error when the failure says to stop.
func (f *Finder) fetch(ctx context.Context, address string) (*Doc, error) {
	log := debuglog.FromContext(ctx)
	start := time.Now()
	status, size, entries, includes := 0, 0, 0, 0
	var doc *Doc
	var err error
	defer func() {
		log.Event("toc.fetch", "url", address, "status", status, "bytes", size, "entries", entries, "includes", includes, "ms", time.Since(start), "err", err)
	}()
	res, e := f.fx().Get(ctx, address, accept)
	stop := stopFrom(address, res, e)
	if e != nil {
		err = e
		return nil, stop
	}
	status, size = res.Status, len(res.Body)
	if res.Status != http.StatusOK {
		err = stop
		return nil, stop
	}
	if len(res.Body) > maxTOC {
		err = fmt.Errorf("larger than %d bytes", maxTOC)
		return nil, nil
	}
	doc, err = Parse(res.Body, res.FinalURL)
	if err != nil {
		return nil, nil
	}
	entries, includes = len(doc.Entries()), len(doc.Includes())
	return doc, nil
}
