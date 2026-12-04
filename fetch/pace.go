package fetch

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"time"
)

// Requests to a host that has a pause are taken one at a time. A request holds
// its host from before the pause until its answer is read, and a redirect moves
// the hold to the host it goes to, so one request never holds two hosts and
// redirects that cross cannot wait for each other.

// hold is what one request, with its redirects, holds.
type hold struct {
	f     *Fetcher
	host  string // the host of the last request made or about to be made
	gate  chan struct{}
	freed sync.Once
}

// holdKey carries a request's hold to the redirect check.
type holdKey struct{}

// delay is the wait wanted between requests to host: the pause, or the host's
// Crawl-delay if longer and robots is obeyed. A Crawl-delay is never waited out
// beyond MaxCrawlDelay: only a request that skips robots.txt can reach a host
// that asks for longer.
func (f *Fetcher) delay(host string) time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	d := f.o.Pause
	if f.o.Robots {
		c := f.crawl[host] // what another run read, until this one has
		if r := f.robots[host]; r != nil {
			c = r.delay
		}
		d = max(d, min(c, f.o.MaxCrawlDelay))
	}
	return d
}

// gateFor is the gate of host in gates, made when first wanted.
func (f *Fetcher) gateFor(gates map[string]chan struct{}, host string) chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	g := gates[host]
	if g == nil {
		g = make(chan struct{}, 1)
		gates[host] = g
	}
	return g
}

// enter waits for a gate.
func enter(ctx context.Context, g chan struct{}) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	select {
	case g <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("%w: %w", ErrUnavailable, ctx.Err())
	}
}

// to readies the hold for a request to u: it lets go of another host, takes
// u's when it has a pause, and waits the pause out. A host barred, before or
// during the wait, is refused.
func (h *hold) to(ctx context.Context, u *url.URL) error {
	host := u.Host
	if h.gate != nil && h.host != host {
		h.leave()
	}
	if h.gate == nil && h.f.delay(host) > 0 {
		g := h.f.gateFor(h.f.gates, host)
		if err := enter(ctx, g); err != nil {
			return err
		}
		h.gate = g
	}
	h.host = host
	if err := h.f.wait(ctx, host); err != nil {
		return err
	}
	return h.f.refused(u)
}

// leave lets go of the host held, if any.
func (h *hold) leave() {
	if h.gate != nil {
		<-h.gate
		h.gate = nil
	}
}

// done ends the request: safe to call more than once.
func (h *hold) done() { h.freed.Do(h.leave) }

// wait sleeps until the delay has passed since the last request to host.
func (f *Fetcher) wait(ctx context.Context, host string) error {
	delay := f.delay(host)
	f.mu.Lock()
	var rem time.Duration
	if last, ok := f.last[host]; ok && delay > 0 {
		rem = delay - f.o.Now().Sub(last)
	}
	f.mu.Unlock()
	if rem > 0 {
		f.sleep(ctx, rem)
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return nil
}

// sleep waits d. With the real clock a cancelled context ends the wait.
func (f *Fetcher) sleep(ctx context.Context, d time.Duration) {
	if f.o.Sleep != nil {
		f.o.Sleep(d)
		return
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}

// touch records that a request to host has just returned.
func (f *Fetcher) touch(host string) {
	f.mu.Lock()
	f.last[host] = f.o.Now()
	f.mu.Unlock()
}
