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
version: 0.0.7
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

date_released: 2026-11-28
---

About this software
===================

## markdownweb 0.0.7

- New package opensearch: Parse reads an OpenSearch 1.1 description (at most 64 KiB, no DOCTYPE or entities, the namespace required, unusable Url elements dropped); Url.Expand fills a results template (terms percent-encoded, an unknown required parameter or an address over 8,000 bytes refused); Policy and Fetch get a description restricted to the offering origin by default, or from any http(s) origin. Service, FromLinks and Discover find the search services a site offers: the page's Link headers, the search key of /.well-known/cmarkfind.json and the urlSearch key of /.well-known/bonbon.json
- fetch.ParseLinks and fetch.Link: the response's Link headers (RFC 8288 subset), carried on fetch.Result.Links and page.Page.Links
- fetch.Options.SameOrigin refuses a redirect to another origin (fetch.ErrCrossOrigin), off by default
- no other behaviour change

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


