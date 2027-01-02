# MCP tools

`opsforge mcp serve` is an MCP server over stdio. It can read names, save requests and cancel them. It cannot approve or run anything.

| Tool | Arguments | Does |
|---|---|---|
| `project_list` | none | Projects, their environments and whether each is production |
| `project_inspect` | `project` | `ok`, `root_missing` or `no_environment` |
| `operation_catalog` | none | Operations, classes, parameters and target kind |
| `change_validate` | `files` | Checks format and limits only; reads no project |
| `change_propose` | `project`, `files` | Saves a change set for review |
| `operation_propose` | `project`, `operation`; optional `environment`, `params`, `flags` | Saves one operation for review. No operation accepts a flag |
| `operation_status` | `request_id` | Status and stored references |
| `request_cancel` | `request_id` | Withdraws a pending request |

Each entry of `files` has `path` and `content`, the whole new file. Unknown arguments are refused. `operation_status` and `request_cancel` see only requests of the same session.

`project_list` marks a project `current` when the server was started inside its
folder. If several are marked, the assistant asks which. If none is, it is told to stop
and ask for `opsforge init` in that folder, or for a start in the project's folder. The
engine does not enforce this: the review shows the project's root, so check it.

`operation_status` returns `pending`, `applied`, `closed` or `expired`, and for an
applied step the stored references (identifiers only). Command output and
rejection reasons are never returned. At most 16 requests wait at once. When the audit log
is nearly full, both propose tools return `limit` with one fixed message;
`request_cancel` still works.

`closed` covers rejected, cancelled, failed and `unknown` requests, so part of a
`closed` request may have happened. Tool errors carry one of `invalid_request`, `policy_denied`, `not_found`, `limit` or `internal`.

Run so far: a scripted client in the Linux end-to-end checks, Claude Code and Copilot CLI.
