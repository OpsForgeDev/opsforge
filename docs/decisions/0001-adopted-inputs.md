# 0001: Start from an empty repository

Status: accepted (roadmap, 2026-12-26)

- All code is new. No earlier decision record, specification or test counts
  unless a record here adopts it. None has been adopted: the old repositories
  were not opened.
- Module `github.com/OpsForgeDev/opsforge`. Licence Apache 2.0.
- Dependencies: standard library, `golang.org/x/sys` (flock, terminal ioctls),
  `golang.org/x/term` (raw mode). BSD-3-Clause. No HCL parser: nothing analyses
  HCL in 0.0.1.
- Strict JSON uses `encoding/json/v2` (standard library in Go 1.27): duplicate
  and case-mismatched names are errors.
- D1: `operation_status` returns stored references, identifiers only.
- D2: unprotected mode may run Homebrew `terraform`, with a warning and the
  binary's hash bound. Protected mode requires a root-owned tool.
- D3: the private repository is `opsforge-next`.
