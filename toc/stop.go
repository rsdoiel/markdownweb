package toc

import (
	"errors"
	"net/http"

	"github.com/rsdoiel/markdownweb/fetch"
)

// stopFrom is why an answer ends a walk of tables of contents: the site says it
// is busy (429 or 503), or the fetcher says to stop. It is nil for any other.
func stopFrom(address string, res *fetch.Result, err error) error {
	switch {
	case errors.Is(err, fetch.ErrStopped):
		return err
	case err == nil && (res.Status == http.StatusTooManyRequests || res.Status == http.StatusServiceUnavailable):
		return &fetch.StopError{URL: address, Status: res.Status}
	}
	return nil
}
