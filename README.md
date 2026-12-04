
# markdownweb

A Go module for the protocol layer of the Markdown web, shared by its readers (cmarkbrowser, cmarkfind) and its writers (antennaApp). Extracted from cmarkbrowser's `internal/` (markdownweb DR-0001).

| Package | Holds |
|---|---|
| `fetch` | the polite HTTP client: pause per host with one request at a time, named User-Agent, bounded redirects, body size and `Retry-After`, per-request settings, opt-in `robots.txt` and a report of what it says, opt-in stop on a failing `robots.txt`, barring a host for the rest of a run |
| `page` | `Fetch` (BonBon's `Accept`, the declared alternate link, the `.md` sibling, `Content-Location`), `FetchOther`, `Classify`, `ReadFile` |
| `toc` | parse `.well-known/toc.opml` (through `rsdoiel/opml`), `Finder` (which toc lists a page, includes followed, with limits; `Pages` lists every page), `Neighbours` (previous and next by BonBon's rule), `LookupLocal`, `Mirror` |
| `slug` | a Markdown heading's fragment identifier (GitHub's rule), one heading at a time or a whole page with `-1`, `-2` for repeats |
| `local` | a site on disk; links confined to the root |
| `reader` | HTML to a Markdown reader view |
| `opensearch` | the search services a site offers (the response `Link` header, `cmarkfind.json`, `bonbon.json`), an OpenSearch 1.1 description read safely, and its URL template filled in |
| `debuglog` | a nil-safe JSON-lines tracer carried in the context |

```shell
go get github.com/rsdoiel/markdownweb
```

Requires Go 1.27.4 or later, `github.com/rsdoiel/frontmatter`, `github.com/rsdoiel/opml`, `github.com/temoto/robotstxt` and `golang.org/x/net`. No Charm, no SQLite, no cgo.

The packages keep the behaviour they had in cmarkbrowser, except `toc.Neighbours`, which since v0.0.4 follows BonBon's rule, `slug`, which is new in v0.0.6, and `opensearch`, new in v0.0.7. `fetch.Fetcher.Rules` and `Do` are new in v0.0.8. Since v0.0.9 requests to a host with a pause are taken one at a time and redirects wait it, and `fetch.Options.StrictRobots` is new. `toc.Finder.Watch` is new in v0.0.10. `fetch.Fetcher.NewRun` is new in v0.0.11, where a 429 or 503 also ends a walk of tables of contents that has no `Watch`, and a local site root may be reached through a symbolic link. `fetch.Fetcher.Bar` is new in v0.0.12 (see `CHANGES.md`).

## Related resources

- [Change log](CHANGES.md)
- [About](about.md)
- [Go package docs](https://pkg.go.dev/github.com/rsdoiel/markdownweb)
- [Getting Help, Reporting bugs](https://github.com/rsdoiel/markdownweb/issues)
