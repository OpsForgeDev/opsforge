# Commands

| Command | Does |
|---|---|
| `opsforge` | Console: projects, requests, review, approve, reject, history |
| `opsforge init` | Register this folder |
| `opsforge approve <id>` | Review and approve one request. Needs a terminal |
| `opsforge approver create\|enroll\|remove\|list` | Approver keys |
| `opsforge project list` | Projects and environments |
| `opsforge project target <project> <environment>` | Set a target |
| `opsforge mcp serve` | MCP server over stdio |
| `opsforge agent install\|remove` | Agent files and MCP entry for your user |
| `opsforge audit verify` | Check the audit chain |
| `opsforge doctor` | What would stop or weaken an approval |
| `opsforge version` | The version |
| `opsforge help` | The command list |

Except for `version` and `help`, `opsforge` refuses to run as root. What has not been tested is listed in [known limits](../security/known-limits.md#not-yet-tested). Console keys are in [console](../guides/console.md).
