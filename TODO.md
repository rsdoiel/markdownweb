# TODO

## v0.0.10: let the caller of `toc.Finder.Pages` stop the walk

- [x] A table-of-contents walk goes on past a server that says to stop. Reproduced with v0.0.9 and `StrictRobots`: the starting outline has five includes that each answer 429; all five are requested, the walk returns no error, and the caller never sees a status (each include is only `Skip{Reason: SkipUnavailable}`).
- [x] A starting outline that answers 429 or 503 comes back as `ErrNoOutline`, so a caller reads "no table of contents" where the server said to stop.
- [x] Cause, in `toc/pages.go`: `Pages` gives the walker a `read` function that turns every status other than 200, and every fetch error, into a `readResult` with a skip reason. `walker.include` records the skip and goes on; only `walker.run` returns an error, and only for the starting outline. With `StrictRobots` the fetcher returns a `*fetch.StopError` for a 429 or 503 whose `Retry-After` is too long, and the response itself when there is none; the walk drops both. The fetcher does not refuse later requests after such an answer.
- [x] When ending the walk: `walker.stopped` (set today at the page limit) already halts `walker.visit` at the next entry; `walker.run` must also return the error and leave `Complete` false.
- [x] Proposed: an exported field on `Finder`, `Watch func(address string, res *fetch.Result, err error) error`. `Pages` calls it after every outline request, the starting one and each include, with what the fetcher returned. A non-nil answer ends the walk: no further request, and `Pages` returns that error as it is, not wrapped in `ErrNoOutline`, with the partial `Listing` and `Complete` false. A nil `Watch` keeps today's behaviour.
- [x] Tests first, at a fake server: a stop on the starting outline; a stop on the second of several includes (no later request, nested includes too); the error matches what `Watch` returned and not `ErrNoOutline`; `Watch` also hears of a transport error and of a robots.txt refusal; no call for an include that is not requested (other host, loop, depth, file limit); nil `Watch` unchanged.
- [x] Doc block and `CHANGES.md`; release prep for v0.0.10.
- [x] Release v0.0.10, then pin it in cmarkfind.

## v0.0.11: a cancelled read must say it was cancelled

- [x] A context cancelled while a response body is being read is lost: the cause was formatted with `%v` or `%s` in `fetch.Fetcher.Do`, in `page.Fetch`, `FetchReader` and `FetchOther`, and in `opensearch` `readFile`, so the error matched `ErrUnavailable` but not `context.Canceled`. Seen on HEAD (5243871), 2026-12-03; fixed that day, with a `cancel_test.go` in each of the three packages. `toc/pages.go` was checked: its `%v` places are local files and parse errors.

## v0.0.11: a site root through a symbolic link

- [x] (2026-12-03) `PagesLocal` and `LookupLocal` read nothing under a root reached through a symbolic link; seen in a race run on macOS, reproduced in `toc/linkroot_test.go` and fixed.

## v0.0.11: a busy site ends a walk

- [x] (2026-12-03) `toc.Finder.Lookup`, `Mirrors` and `Pages` without a `Watch` went on asking after a 429 or 503. Reproduced in `toc/stop_test.go` and fixed.
- [ ] `Lookup` and `Mirrors` use the program's fetcher as it is; cmarkbrowser's asks for no pause and does not read `robots.txt`. To measure, then decide.

## Other

- cmarkbrowser does not recognise a Setext heading that spans several lines; a fragment link to one opens the page at the top.
- `toc.Includes` resolves against the base and keeps its own include walk; `opml.Includes` returns raw addresses. Left as is in M1.

## GitHub

- [ ] issue #1 BonBon breaking changes in v0.6.58
      Dave's made some changes to BonBon and how it handles things. This touches on the image question that came up
      in development CMarkBrowser. More details see https://github.com/scripting/BonBon/issues/31

