package fetch

import (
	"fmt"
	"net/url"
	"strings"
)

// ErrBarred marks a request to a host the caller barred with Bar. It is also an
// ErrUnavailable. It is not an ErrStopped: the caller chose it, not the site.
var ErrBarred = fmt.Errorf("%w: the host is barred for this run", ErrUnavailable)

/** Bar has the Fetcher ask nothing more of a host in this run: not a page, not
 * robots.txt, and no redirect that leads there is followed. A request that is
 * waiting for the host, for its pause or a Retry-After, is not sent. A request
 * already sent is not interrupted. For a crawler of many hosts that must leave
 * one alone and go on with the others. NewRun forgets every bar.
 *
 * The host is href's host name, case ignored, with its port; a default port
 * (80 for http, 443 for https) counts as none, so http and https on their
 * default ports are one host.
 *
 * A robots.txt that redirects to a barred host cannot be read; with
 * StrictRobots that stops the host it belongs to, as any unread robots.txt.
 *
 * Parameters:
 *   href (string) — any http or https address on the host
 *
 * Returns:
 *   error — wraps ErrData when href is not an http or https address
 *
 * Example:
 *   if errors.Is(err, fetch.ErrStopped) { f.Bar(addr) }
 */
func (f *Fetcher) Bar(href string) error {
	u, err := parseHTTP(href)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.barred[barKey(u)] = true
	return nil
}

// barKey is the name a host is barred under.
func barKey(u *url.URL) string {
	host := strings.ToLower(u.Host)
	switch strings.ToLower(u.Scheme) {
	case "http":
		return strings.TrimSuffix(host, ":80")
	case "https":
		return strings.TrimSuffix(host, ":443")
	}
	return host
}

// refused is the error for a request to u when its host is barred, else nil.
func (f *Fetcher) refused(u *url.URL) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.barred[barKey(u)] {
		return fmt.Errorf("%w: %s", ErrBarred, u)
	}
	return nil
}
