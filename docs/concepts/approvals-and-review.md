# Approvals and the review screen

A request waits 15 minutes. An approval lasts 5. At most 16 requests wait at once.

## The review screen

- A screen taller than the terminal is shown a page at a time: enter goes on,
  `r` rejects, anything else leaves the request pending. `a` is offered only
  after the last page. That shows the text reached the screen, not that anyone
  read it. The terminal size is read once, so shrinking the window during a
  review can push rows into the scrollback.
- Long lines are broken by OpsForge; each continuation starts with `~`.
- The screen ends with a summary next to the question: each file with its added
  and removed line counts, plan counts, and every warning. A paged review also
  starts with it.
- Diffs show only the changed lines and their context. A file too different to
  compare (a large rewrite of a large file) is shown as all old lines then all
  new ones, and says so, on the screen and in the summary.

A review that takes longer than five minutes to read is refused; see [known limits](../security/known-limits.md).
