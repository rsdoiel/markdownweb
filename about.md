---
title: markdownweb
abstract: |-
  A Go module for the protocol layer of the Markdown web: fetch a page as Markdown (BonBon's Accept, the declared alternate link, the .md sibling), read a site's toc.opml and find a page's neighbours, browse a site on disk, convert HTML to a Markdown reader view, and find the search services a site offers.
authors:
  - family_name: Doiel
    given_name: R. S.
    id: https://orcid.org/0000-0003-0900-6903


maintainer:
  - family_name: Doiel
    given_name: R. S.
    id: https://orcid.org/0000-0003-0900-6903

repository_code: https://github.com/rsdoiel/markdownweb
version: 0.0.9
license_url: https://www.gnu.org/licenses/agpl-3.0.txt

programming_language:
  - Go >= 1.27.4

keywords:
  - markdown web
  - bonbon
  - opml
  - toc
  - markdown
  - reader
  - robots.txt
  - fetcher

date_released: 2026-12-02
---

About this software
===================

## markdownweb 0.0.9

- Every redirect hop waits the host's pause, redirects of robots.txt included
- Requests to a host that has a pause, or an obeyed Crawl-delay, are taken one at a time: Get, GetIf and Do hold the host until the body is read, Open until the headers arrive
- robots.txt is read once for a host even when requests are made at the same moment
- A cancelled context ends a wait for a host or a pause, and the error of a cancelled or failed request matches context.Canceled or its cause
- fetch.Options.StrictRobots, fetch.StopError and fetch.ErrStopped: robots.txt is read before anything else on a host, also with Robots off, and nothing more is asked unless the answer is a 2xx, 403, 404 or 410; a 429 or 503 with a Retry-After within the bound is asked once more. Off by default

## Authors

- [R. S. Doiel](https://orcid.org/0000-0003-0900-6903)




## Maintainers

- [R. S. Doiel](https://orcid.org/0000-0003-0900-6903)


A Go module for the protocol layer of the Markdown web: fetch a page as Markdown (BonBon's Accept, the declared alternate link, the .md sibling), read a site's toc.opml and find a page's neighbours, browse a site on disk, convert HTML to a Markdown reader view, and find the search services a site offers.

- [License](https://www.gnu.org/licenses/agpl-3.0.txt)
- [Code Repository](https://github.com/rsdoiel/markdownweb)
  - [Issue Tracker](https://github.com/rsdoiel/markdownweb/issues)

## Programming languages

- Go >= 1.27.4




## Software Requirements

- Go >= 1.27.4
- github.com/rsdoiel/frontmatter >= 0.0.1
- github.com/rsdoiel/opml >= 0.0.12
- github.com/temoto/robotstxt >= 1.1.2
- golang.org/x/net >= 0.55.0


## Software Suggestions

- CMTools >= 0.0.46
- GNU Make >= 3


