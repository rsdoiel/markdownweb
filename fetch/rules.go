package fetch

import (
	"context"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"time"

	"github.com/temoto/robotstxt"
)

/** Rules is what a host's robots.txt says to a Fetcher's User-Agent, in the
 * group the Fetcher obeys.
 *
 * Fields:
 *   Address (string)          — where the file was asked for
 *   Status (int)              — the status code of the answer
 *   Found (bool)              — the host served the file (a 2xx)
 *   Unparsable (bool)         — the file was served but cannot be parsed, so it restricts nothing
 *   AllForbidden (bool)       — the host answered 5xx, so nothing may be requested
 *   CrawlDelay (time.Duration) — the group's Crawl-delay, 0 when it has none; it may be over Options.MaxCrawlDelay
 *   Allow ([]string)          — the group's Allow paths, in the order of the file
 *   Disallow ([]string)       — the group's Disallow paths, in the order of the file
 *   Sitemaps ([]string)       — the Sitemap lines, as written
 *
 * Example:
 *   r, err := f.Rules(ctx, "https://example.org/")
 *   if err == nil && r.AllForbidden { fmt.Println("nothing may be read") }
 */
type Rules struct {
	Address      string
	Status       int
	Found        bool
	Unparsable   bool
	AllForbidden bool
	CrawlDelay   time.Duration
	Allow        []string
	Disallow     []string
	Sitemaps     []string

	data  *robotstxt.RobotsData
	agent string
}

/** Allows reports whether the file allows the Fetcher's User-Agent to request a
 * path. It answers from the file alone: Options.Robots and a Crawl-delay over
 * the bound do not change it.
 *
 * Parameters:
 *   requestURI (string) — a path with its query, as url.URL.RequestURI gives it
 *
 * Returns:
 *   bool — true when the path may be requested
 *
 * Example:
 *   ok := r.Allows("/private/page.md")
 */
func (r *Rules) Allows(requestURI string) bool {
	return r.data.TestAgent(requestURI, r.agent)
}

/** Rules reports what the robots.txt of href's host says. It is the Fetcher's
 * one read of that file: a later request obeys the same answer, and a host
 * already asked is not asked again. It reads the file whether Options.Robots is
 * on or off; with it off nothing in the file changes what the Fetcher does.
 *
 * Parameters:
 *   ctx  (context.Context) — cancels the request
 *   href (string)          — any http or https address on the host
 *
 * Returns:
 *   *Rules — what the file says; a missing file is not an error
 *   error  — wraps ErrData (bad address) or ErrUnavailable (cannot reach); with
 *            Options.StrictRobots a *StopError for an answer that stops
 *
 * Example:
 *   r, err := f.Rules(ctx, "https://example.org/blog/")
 */
func (f *Fetcher) Rules(ctx context.Context, href string) (*Rules, error) {
	u, err := parseHTTP(href)
	if err != nil {
		return nil, err
	}
	h := f.rulesFor(ctx, u)
	if h.data == nil {
		return nil, h.err
	}
	r := &Rules{
		Address:      u.Scheme + "://" + u.Host + "/robots.txt",
		Status:       h.status,
		Found:        h.status >= 200 && h.status < 300,
		Unparsable:   h.unparsable,
		AllForbidden: h.status >= 500 && h.status < 600,
		CrawlDelay:   h.delay,
		Sitemaps:     append([]string(nil), h.data.Sitemaps...),
		data:         h.data,
		agent:        f.token(),
	}
	if h.unparsable {
		r.Sitemaps = sitemapLines(h.body)
	}
	if g := h.data.FindGroup(r.agent); g != nil {
		r.Allow, r.Disallow = groupPaths(g)
	}
	return r, nil
}

func parseHTTP(href string) (*url.URL, error) {
	u, err := url.Parse(href)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%w: bad URL %q", ErrData, href)
	}
	return u, nil
}

// groupPaths lists a group's paths. The robotstxt library does not export them,
// and reading the file a second time could disagree with what is obeyed, so
// they are read from the library's own parse by reflection. The tests fail if a
// new version of the library renames these fields.
func groupPaths(g *robotstxt.Group) (allow, disallow []string) {
	rules := reflect.ValueOf(g).Elem().FieldByName("rules")
	for i := 0; i < rules.Len(); i++ {
		rule := rules.Index(i).Elem()
		path := rule.FieldByName("path").String()
		if p := rule.FieldByName("pattern"); !p.IsNil() {
			path = unpattern(p.Elem().FieldByName("expr").String())
		}
		if rule.FieldByName("allow").Bool() {
			allow = append(allow, path)
		} else {
			disallow = append(disallow, path)
		}
	}
	return allow, disallow
}

// unpattern turns the library's regular expression for a wildcard path back
// into the path: ".*" was "*", "\x" was x, and a bare "$" was "$".
func unpattern(expr string) string {
	var b strings.Builder
	for i := 0; i < len(expr); i++ {
		switch {
		case expr[i] == '\\' && i+1 < len(expr):
			i++
			b.WriteByte(expr[i])
		case expr[i] == '.' && i+1 < len(expr) && expr[i+1] == '*':
			i++
			b.WriteByte('*')
		default:
			b.WriteByte(expr[i])
		}
	}
	return b.String()
}

// sitemapLines reads the Sitemap lines of a file the library cannot parse: they
// belong to no group, so a fault elsewhere does not spoil them.
func sitemapLines(body []byte) (out []string) {
	for _, line := range strings.FieldsFunc(string(body), func(r rune) bool { return r == '\n' || r == '\r' }) {
		line, _, _ = strings.Cut(line, "#")
		k, v, found := strings.Cut(line, ":")
		if v = strings.TrimSpace(v); found && v != "" && strings.EqualFold(strings.TrimSpace(k), "sitemap") {
			out = append(out, v)
		}
	}
	return out
}
