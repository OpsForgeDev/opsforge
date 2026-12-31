# 0004: When an approval starts, and what a person waits for

Status: **proposed** for 0.0.3. Accepted when the owner merges it.

## Context

Two limits of 0.0.2 made careful use harder than careless use.

- **N2.** The five minutes of an approval started before the review was shown. A
  person who read for longer was refused after Touch ID or `sudo`, and started
  again at the first page.
- **M3.** Every propose and status call read every saved request while it held the
  queue lock, and verified the whole audit log while it held the audit lock. A
  person's approve and reject waited for both. Requests are never deleted, so an
  assistant that calls in a loop made that wait grow.

## Decision

1. **The approval lasts five minutes from the moment the person answers `a`.** The
   nonce and every fact stay the ones that were reviewed; only the two times are
   set then. The rebuild and comparison just before the start are unchanged, so
   what changed while the review was read is refused. A request still waits 15
   minutes in all, and one that closed meanwhile is refused before Touch ID or
   `sudo` is asked.
2. **Reading a saved request takes no lock.** A record is replaced in one step, and
   every change starts from the status it finds under the lock.
3. **Empty files in `open/` name the requests that are not closed.** Proposing
   counts them and recovery reads them, instead of opening every record.
4. **An entry that an assistant causes verifies only the entry it follows.** Every
   entry a person causes still verifies the whole chain first, before anything can
   run.

## Alternatives

- *A longer approval.* It would also lengthen the time in which a signature can be
  used. The problem was when the time started, not how long it is.
- *Rebuild before signing too.* It finds a change earlier, and costs a second hash
  of the project. The rebuild after signing is needed in any case.
- *Delete or archive old requests.* Changes what the record keeps, and does not
  help while an assistant is calling.
- *Limit how often an assistant may call.* Needs a clock and state for each
  session, and a session can be restarted.

## Security

- S2 and S3 hold: `TestN2ChangedDuringALongReview`, `TestS3ChangedAfterReview`.
- S8 holds for what runs: a decision is recorded only after the whole chain is
  verified. What is new: an assistant can add a proposal to a log that is damaged
  further up. The damage stops the next decision
  (`TestS8DamageStopsPeopleAfterAnAssistant`).
- A crash leaves at worst a name in `open/`. A waiting one counts against the 16
  until it expires.
- An unreadable closed request no longer stops new proposals. It still stops what
  reads it, and the console's figures.

## Operations

- 0.0.3 makes `open/` itself. A request saved by 0.0.2 has no name there: it can be
  approved and rejected as before, and does not count against the 16.
- A run of 0.0.2 that died just before the upgrade is found by the console and by
  approving that request, not by approving another one.
- Going back to 0.0.2 works: it ignores `open/`.

## Consequences

Measured on Linux arm64 with 40 closed 1 MiB requests and six processes that
propose, ask and cancel in a loop. Median, with the longest in brackets:

| Audit log | Read before a review, 0.0.2 | now | Reject, 0.0.2 | now |
|---|---|---|---|---|
| empty | 806 ms (1.2 s) | 3 ms (4 ms) | 12 ms (35 ms) | 32 ms (41 ms) |
| 20 MiB | 876 ms (1.8 s) | 3 ms (3 ms) | 196 ms (208 ms) | 238 ms (435 ms) |
| 49 MiB | 831 ms (1.7 s) | 4 ms (7 ms) | 458 ms (488 ms) | 610 ms (683 ms) |

The reject column needs reading with care. In 0.0.2 each reject here followed a
read that had already waited. With only the reads fixed, it took 1.3 s at 20 MiB:
that is what the fourth decision removes. What is left is one verification of the
log, which grows with the log and does not depend on the assistants.

To repeat it: `OPSFORGE_MEASURE=1 go test -run MeasureWait -v ./internal/intake`
