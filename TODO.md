# TODO

- cmarkbrowser does not recognise a Setext heading that spans several lines; a fragment link to one opens the page at the top.
- `toc.Includes` resolves against the base and keeps its own include walk; `opml.Includes` returns raw addresses. Left as is in M1.
- `fetch`: a redirect hop does not get its own pause. The redirect response does not reset the host's timer, so the follow-up request can go at once.
