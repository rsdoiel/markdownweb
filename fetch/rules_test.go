package fetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestResultCarriesTheResponseHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("RateLimit-Policy", "100;w=60")
		w.Header().Add("X-RateLimit-Limit", "100")
		w.WriteHeader(429)
	}))
	defer srv.Close()
	f, _ := newTest(Options{})
	res, err := f.Get(context.Background(), srv.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	if res.Header.Get("RateLimit-Policy") != "100;w=60" || res.Header.Get("x-ratelimit-limit") != "100" {
		t.Fatalf("header %v", res.Header)
	}
}

const someRules = `# comment
User-agent: *
Disallow: /everyone/

User-agent: cmarkfind
User-agent: other
Disallow: /private/
Disallow: /*.pdf$
Allow: /private/open/
Crawl-delay: 2.5

Sitemap: https://example.org/map.xml
`

func rules(t *testing.T, o Options, status int, robots string) *Rules {
	t.Helper()
	srv, _ := robotsSite(status, robots)
	t.Cleanup(srv.Close)
	f, _ := newTest(o)
	r, err := f.Rules(context.Background(), srv.URL+"/folder/")
	if err != nil {
		t.Fatal(err)
	}
	if r.Address != srv.URL+"/robots.txt" || r.Status != status {
		t.Fatalf("address %q status %d", r.Address, r.Status)
	}
	return r
}

func TestRulesForTheNamedGroup(t *testing.T) {
	r := rules(t, Options{UserAgent: "cmarkfind/0.1"}, 200, someRules)
	if !r.Found || r.Unparsable || r.AllForbidden {
		t.Fatalf("%+v", r)
	}
	if want := []string{"/private/", "/*.pdf$"}; !reflect.DeepEqual(r.Disallow, want) {
		t.Errorf("disallow %q, want %q", r.Disallow, want)
	}
	if want := []string{"/private/open/"}; !reflect.DeepEqual(r.Allow, want) {
		t.Errorf("allow %q, want %q", r.Allow, want)
	}
	if r.CrawlDelay != 2500*time.Millisecond {
		t.Errorf("delay %s", r.CrawlDelay)
	}
	if want := []string{"https://example.org/map.xml"}; !reflect.DeepEqual(r.Sitemaps, want) {
		t.Errorf("sitemaps %q", r.Sitemaps)
	}
	for path, want := range map[string]bool{"/everyone/a": true, "/private/a": false, "/private/open/a": true, "/x/a.pdf": false, "/x/a.pdf?q=1": true} {
		if r.Allows(path) != want {
			t.Errorf("Allows(%q) = %v", path, !want)
		}
	}
}

func TestRulesWildcardPathsReadBackAsWritten(t *testing.T) {
	r := rules(t, Options{}, 200, "User-agent: *\nDisallow: /a.b/*/c?d=(1)+[2]\nDisallow: *.md$\nDisallow: x/*\n")
	if want := []string{"/a.b/*/c?d=(1)+[2]", "*.md$", "/x/"}; !reflect.DeepEqual(r.Disallow, want) {
		t.Errorf("disallow %q, want %q", r.Disallow, want)
	}
}

func TestRulesStarGroupWhenNoneIsNamed(t *testing.T) {
	r := rules(t, Options{UserAgent: "someone/1"}, 200, someRules)
	if want := []string{"/everyone/"}; !reflect.DeepEqual(r.Disallow, want) || r.Allow != nil || r.CrawlDelay != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestRulesNoGroupForTheAgent(t *testing.T) {
	r := rules(t, Options{UserAgent: "someone/1"}, 200, "User-agent: other\nDisallow: /\n")
	if !r.Found || r.Disallow != nil || !r.Allows("/a") {
		t.Fatalf("%+v", r)
	}
}

func TestRules404IsNotFoundAndRestrictsNothing(t *testing.T) {
	r := rules(t, Options{}, 404, "User-agent: *\nDisallow: /\n")
	if r.Found || r.AllForbidden || r.Disallow != nil || !r.Allows("/a") {
		t.Fatalf("%+v", r)
	}
}

func TestRules5xxForbidsEverything(t *testing.T) {
	r := rules(t, Options{}, 503, "")
	if r.Found || !r.AllForbidden || r.Allows("/a") {
		t.Fatalf("%+v", r)
	}
}

func TestRulesUnparsableFileKeepsItsSitemaps(t *testing.T) {
	r := rules(t, Options{}, 200, "User-agent: *\nDisallow: /\nCrawl-delay: soon\nSitemap: /map.xml # here\n")
	if !r.Found || !r.Unparsable || r.Disallow != nil || !r.Allows("/a") {
		t.Fatalf("%+v", r)
	}
	if want := []string{"/map.xml"}; !reflect.DeepEqual(r.Sitemaps, want) {
		t.Errorf("sitemaps %q", r.Sitemaps)
	}
}

func TestRulesCrawlDelayBeyondBoundIsReportedNotAnError(t *testing.T) {
	r := rules(t, Options{Robots: true}, 200, "User-agent: *\nCrawl-delay: 3600\n")
	if r.CrawlDelay != time.Hour {
		t.Fatalf("%+v", r)
	}
}

func TestRulesUnreachableIsErrUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	f, _ := newTest(Options{})
	if _, err := f.Rules(context.Background(), srv.URL); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err %v", err)
	}
}

func TestRulesBadURLIsErrData(t *testing.T) {
	f, _ := newTest(Options{})
	if _, err := f.Rules(context.Background(), "ftp://x/"); !errors.Is(err, ErrData) {
		t.Fatalf("err %v", err)
	}
}

func TestRulesCancelledReadIsNotRemembered(t *testing.T) {
	srv, _ := robotsSite(200, "")
	defer srv.Close()
	f, _ := newTest(Options{Robots: true})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.Rules(ctx, srv.URL); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err %v", err)
	}
	if _, err := f.Get(context.Background(), srv.URL+"/a", ""); err != nil {
		t.Fatalf("after a cancelled read: %v", err)
	}
}

func TestRulesAndRequestsShareOneReadOfRobots(t *testing.T) {
	srv, hits := robotsSite(200, "User-agent: *\nDisallow: /private/\n")
	defer srv.Close()
	f, _ := newTest(Options{Robots: true})
	ctx := context.Background()
	f.Rules(ctx, srv.URL+"/")
	f.Get(ctx, srv.URL+"/a", "")
	f.Rules(ctx, srv.URL+"/b/")
	if want := "/robots.txt /a"; strings.Join(*hits, " ") != want {
		t.Fatalf("hits %q", *hits)
	}
}

func TestRulesWithRobotsOffDoNotRaiseThePause(t *testing.T) {
	srv, _ := robotsSite(200, "User-agent: *\nDisallow: /\nCrawl-delay: 9\n")
	defer srv.Close()
	f, c := newTest(Options{Pause: time.Second})
	ctx := context.Background()
	if _, err := f.Rules(ctx, srv.URL); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Get(ctx, srv.URL+"/a", ""); err != nil {
		t.Fatal(err)
	}
	if c.total() != time.Second {
		t.Fatalf("slept %s", c.total())
	}
}

func TestDoSetsABodyLimitForOneRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("0123456789")) }))
	defer srv.Close()
	f, _ := newTest(Options{MaxBody: 4})
	ctx := context.Background()
	if res, err := f.Do(ctx, srv.URL, Request{MaxBody: 10}); err != nil || len(res.Body) != 10 {
		t.Fatalf("raised: %v %v", res, err)
	}
	if _, err := f.Do(ctx, srv.URL, Request{MaxBody: 9}); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("over: %v", err)
	}
	if _, err := f.Do(ctx, srv.URL, Request{}); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("default: %v", err)
	}
}

func TestDoSendsAcceptAndValidators(t *testing.T) {
	var accept, match string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		accept, match = r.Header.Get("Accept"), r.Header.Get("If-None-Match")
	}))
	defer srv.Close()
	f, _ := newTest(Options{})
	if _, err := f.Do(context.Background(), srv.URL, Request{Accept: "text/x-opml", Validators: Validators{ETag: `"v"`}}); err != nil {
		t.Fatal(err)
	}
	if accept != "text/x-opml" || match != `"v"` {
		t.Fatalf("accept %q match %q", accept, match)
	}
}

func TestSkipRobotsAsksADisallowedPathAndItsRedirect(t *testing.T) {
	var hits []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.URL.Path)
		switch r.URL.Path {
		case "/robots.txt":
			w.Write([]byte("User-agent: *\nDisallow: /\nCrawl-delay: 5\n"))
		case "/a":
			http.Redirect(w, r, "/b", 302)
		}
	}))
	defer srv.Close()
	f, c := newTest(Options{Robots: true, Pause: time.Second})
	ctx := context.Background()
	if _, err := f.Rules(ctx, srv.URL); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Do(ctx, srv.URL+"/a", Request{SkipRobots: true}); err != nil {
		t.Fatal(err)
	}
	if want := "/robots.txt /a /b"; strings.Join(hits, " ") != want {
		t.Fatalf("hits %q", hits)
	}
	if c.total() != 10*time.Second { // the Crawl-delay before /a and before /b
		t.Fatalf("slept %s", c.total())
	}
	if _, err := f.Get(ctx, srv.URL+"/a", ""); !errors.Is(err, ErrForbidden) {
		t.Fatalf("the exemption is for one request: %v", err)
	}
}

func TestSkipRobotsDoesNotReadRobots(t *testing.T) {
	srv, hits := robotsSite(200, "User-agent: *\nDisallow: /\n")
	defer srv.Close()
	f, _ := newTest(Options{Robots: true})
	if _, err := f.Do(context.Background(), srv.URL+"/a", Request{SkipRobots: true}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(*hits, " ") != "/a" {
		t.Fatalf("hits %q", *hits)
	}
}

func TestSkipRobotsNeverWaitsLongerThanMaxCrawlDelay(t *testing.T) {
	srv, _ := robotsSite(200, "User-agent: *\nCrawl-delay: 3600\n")
	defer srv.Close()
	f, c := newTest(Options{Robots: true, Pause: time.Second})
	ctx := context.Background()
	f.Rules(ctx, srv.URL)
	if _, err := f.Do(ctx, srv.URL+"/a", Request{SkipRobots: true}); err != nil {
		t.Fatal(err)
	}
	if c.total() != 30*time.Second {
		t.Fatalf("slept %s", c.total())
	}
}
