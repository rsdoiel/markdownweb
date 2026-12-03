package toc

import (
	"context"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/rsdoiel/markdownweb/debuglog"
	"github.com/rsdoiel/markdownweb/local"
)

/** LookupLocal is Lookup for a page in a local site (cmarkbrowser DR-0001): the
 * table of contents is read from the files under the site root, nothing is
 * fetched from the network. The site root's .well-known/toc.opml is read first,
 * then the ones in the folders down to the page, nearest first, with the
 * outlines it includes merged under the same limits as Lookup. An outline
 * lists the published site's addresses, so an entry matches the page when its
 * path ends with the page's path below the root, whatever its scheme and host;
 * the neighbours come back as absolute paths of files that exist inside the
 * root, and a line whose file does not exist is passed over for the next
 * one, as BonBon passes over a neighbour with nothing at its address.
 *
 * Parameters:
 *   ctx (context.Context) — cancellation and the debug logger
 *   root (string) — the site root, absolute; it may pass through symbolic links
 *   pagePath (string) — the absolute path of the page being shown
 *
 * Returns:
 *   Result — Prev and Next are paths, TOC is the outline's path, all under the
 *     root as given
 *
 * Example:
 *   r := finder.LookupLocal(ctx, "/site", "/site/blog/a.md")
 */
func (f *Finder) LookupLocal(ctx context.Context, root, pagePath string) Result {
	log := debuglog.FromContext(ctx)
	site := newLocalRoot(root)
	relPage, err := filepath.Rel(root, pagePath)
	if err != nil || strings.HasPrefix(relPage, "..") {
		return Result{}
	}
	rel := filepath.ToSlash(relPage)
	cands := []string{filepath.Join(root, filepath.FromSlash(FileName))}
	for dir := filepath.Dir(pagePath); dir != root && len(cands) < maxProbes && strings.HasPrefix(dir, root); dir = filepath.Dir(dir) {
		cands = append(cands, filepath.Join(dir, filepath.FromSlash(FileName)))
	}
	var res Result
	for _, c := range cands {
		budget := maxFetches
		doc := f.getLocal(site, c, map[string]bool{}, 0, &budget)
		if doc == nil {
			continue
		}
		if before, after, ok := doc.StopsByPath(rel); ok {
			// BonBon passes over a line with nothing at its address; for files that is free
			res = Result{Before: existing(site, before), After: existing(site, after), TOC: c, Found: true}
			res.Prev, res.Next = firstOf(res.Before), firstOf(res.After)
			break
		}
	}
	log.Event("toc.lookup", "local", true, "page", pagePath, "toc", res.TOC, "found", res.Found, "prev", res.Prev, "next", res.Next)
	return res
}

// localRoot is a site root as the caller gave it, which may pass through
// symbolic links, and the site it is on disk.
type localRoot struct {
	given string
	site  *local.Site
}

func newLocalRoot(root string) *localRoot {
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		real = root // no such folder: nothing will be found in it
	}
	return &localRoot{given: root, site: &local.Site{Root: real}}
}

// find says where file, which must be inside the root once symbolic links are
// evaluated, really is, and names that place under the root as it was given.
func (r *localRoot) find(file string) (given, real string, err error) {
	real, err = r.site.Inside(file)
	if err != nil {
		return "", "", err
	}
	return filepath.Join(r.given, filepath.FromSlash(r.below(real))), real, nil
}

// below is the slash path of a real file below the root.
func (r *localRoot) below(real string) string {
	rel, _ := filepath.Rel(r.site.Root, real)
	return filepath.ToSlash(rel)
}

// existing maps the candidates from an outline to the files under the root
// that exist, in order, leaving out those with none.
func existing(site *localRoot, addresses []string) []string {
	var out []string
	for _, a := range addresses {
		if p, ok := mapToRoot(site, a); ok {
			out = append(out, p)
		}
	}
	return out
}

// mapToRoot finds the file under the site root that an outline address names:
// the longest suffix of its path that is a file inside the root.
func mapToRoot(site *localRoot, address string) (string, bool) {
	u, err := url.Parse(address)
	if err != nil {
		return "", false
	}
	p := path.Clean("/" + u.Path)
	if strings.HasSuffix(u.Path, "/") || p == "/" {
		p = path.Join(p, "index.md")
	}
	segs := strings.Split(strings.TrimPrefix(p, "/"), "/")
	for i := range segs {
		cand := filepath.Join(site.given, filepath.FromSlash(strings.Join(segs[i:], "/")))
		info, err := os.Stat(cand)
		if err != nil || info.IsDir() {
			continue
		}
		if found, _, err := site.find(cand); err == nil {
			return found, true
		}
	}
	return "", false
}

// getLocal reads one outline file and merges its includes; nil for any
// failure. Everything read is cached, failures too.
func (f *Finder) getLocal(site *localRoot, file string, inProgress map[string]bool, depth int, budget *int) *Doc {
	key := "local:" + file
	f.mu.Lock()
	if c, ok := f.cache[key]; ok {
		f.mu.Unlock()
		return c.doc
	}
	f.mu.Unlock()
	if inProgress[key] || *budget <= 0 {
		return nil
	}
	*budget--
	inProgress[key] = true
	defer delete(inProgress, key)

	doc := readLocalOutline(site, file)
	if doc != nil && depth < maxIncludeDepth {
		for _, inc := range doc.Includes() {
			target, ok := mapToRoot(site, inc)
			if !ok {
				continue
			}
			if child := f.getLocal(site, target, inProgress, depth+1, budget); child != nil {
				doc.Splice(inc, child)
			}
		}
	}
	f.mu.Lock()
	f.cache[key] = &fetched{doc: doc}
	f.mu.Unlock()
	return doc
}

// readLocalOutline reads and parses one outline file inside the root.
func readLocalOutline(site *localRoot, file string) *Doc {
	_, real, err := site.find(file)
	if err != nil {
		return nil
	}
	info, err := os.Stat(real)
	if err != nil || info.IsDir() || info.Size() > maxTOC {
		return nil
	}
	body, err := os.ReadFile(real)
	if err != nil {
		return nil
	}
	doc, err := Parse(body, "http://site.local/"+site.below(real))
	if err != nil {
		return nil
	}
	return doc
}
