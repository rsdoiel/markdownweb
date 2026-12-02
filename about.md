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
version: 0.0.8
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

## markdownweb 0.0.8

- fetch.Fetcher.Rules and fetch.Rules: what a host's robots.txt says to the fetcher's User-Agent (found, status, Crawl-delay, allowed and disallowed paths, sitemaps, and Allows for one path), from the fetcher's one read of the file
- fetch.Fetcher.Do and fetch.Request: a request with its own body limit, or one that is not subject to robots.txt but keeps the pause
- fetch.Result.Header: every header of the response
- With Options.Robots off, reading robots.txt through Rules changes nothing the fetcher does; a read of robots.txt that the caller's context cancels is no longer remembered for the host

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


