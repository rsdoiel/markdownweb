package fetch

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// ErrStopped marks an answer after which, with Options.StrictRobots, nothing
// more should be asked of a host. A StopError is both this and ErrUnavailable.
var ErrStopped = errors.New("the site's answer ends the run")

/** StopError is an answer that stops a Fetcher with Options.StrictRobots. For
 * robots.txt the Fetcher itself makes no further request to the host. For
 * another address it reports only a 429 or 503 that asks for a longer wait
 * than MaxRetryAfter, and what to do next is the caller's choice.
 *
 * Fields:
 *   URL (string)               — the address that was asked
 *   Status (int)               — the status of the answer, 0 when there was none
 *   RetryAfter (time.Duration) — the wait a 429 or 503 asked for, when it is why
 *   Err (error)                — why there was no answer, nil when there was one
 *
 * Example:
 *   var s *fetch.StopError
 *   if errors.As(err, &s) { fmt.Println("stopped by status", s.Status) }
 */
type StopError struct {
	URL        string
	Status     int
	RetryAfter time.Duration
	Err        error
}

/** Error is the message: the address, and the status or why there was none.
 *
 * Returns:
 *   string — one line
 *
 * Example:
 *   fmt.Println(err) // server unavailable: https://example.org/robots.txt: robots.txt answered HTTP 500
 */
func (e *StopError) Error() string {
	what := "the server"
	if u, err := url.Parse(e.URL); err == nil && u.Path == "/robots.txt" {
		what = "robots.txt"
	}
	switch {
	case e.Err != nil:
		return e.Err.Error() // it names the address already
	case e.RetryAfter > 0:
		return fmt.Sprintf("%v: %s: %s answered HTTP %d and asks to wait %s", ErrUnavailable, e.URL, what, e.Status, e.RetryAfter)
	}
	return fmt.Sprintf("%v: %s: %s answered HTTP %d", ErrUnavailable, e.URL, what, e.Status)
}

/** Unwrap makes a StopError match ErrStopped, ErrUnavailable and its cause.
 *
 * Returns:
 *   []error — the errors it is
 *
 * Example:
 *   ok := errors.Is(err, fetch.ErrStopped)
 */
func (e *StopError) Unwrap() []error {
	if e.Err != nil {
		return []error{ErrStopped, ErrUnavailable, e.Err}
	}
	return []error{ErrStopped, ErrUnavailable}
}

// readableRobots reports whether, with StrictRobots, an answer for robots.txt
// lets the run go on: a file, or one of the statuses that mean there is none.
func readableRobots(status int) bool {
	switch status {
	case http.StatusForbidden, http.StatusNotFound, http.StatusGone:
		return true
	}
	return status >= 200 && status < 300
}
