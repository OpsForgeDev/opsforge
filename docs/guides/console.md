# Console

Run `opsforge` with no arguments. It lists projects and pending requests, shows a review, rejects with a reason, and shows the history from the audit log. To approve, it starts `opsforge approve` on the same terminal, so the [review screen](../concepts/approvals-and-review.md) and Touch ID or `sudo` are the same. In unprotected mode it shows a warning first.

## What it shows

```
╭──────────────────────────────────────────────────────────────────────────────╮
│ >_▘ OPSFORGE 0.0.2 [3 waiting]                            install: protected │
╰──────────────────────────────────────────────────────────────────────────────╯
 Projects          Waiting           Applied today     Failed today
 2                 3                 1                 1
┌─────────────────────────────┬─────────┬──────────────────────┬───────────────┐
│ Project                     │ Waiting │ Last operation       │ Status        │
├─────────────────────────────┼─────────┼──────────────────────┼───────────────┤
│ > shop-infra                │       1 │ terraform.plan       │ pending       │
│   PRODUCTION website        │       1 │ terraform.apply      │ pending       │
│   billing                   │       1 │ project.register     │ pending       │
└─────────────────────────────┴─────────┴──────────────────────┴───────────────┘
┃ ! PRODUCTION terraform.apply in website failed at 10:02                      ┃
┃ ! terraform.plan in shop-infra expires in 4 min                              ┃
 enter open  n register  H history  ? help  q quit
```

- **Header.** Every screen but the review and the unprotected alert starts with `>_▘ OPSFORGE`, the version, the number waiting and the install mode. `>_▘` is the mark of the website: a block with the prompt cut out of it, and a green square beside it.
- **Production.** A project is marked `PRODUCTION` when any of its environments is production or not confirmed; a request, when its own is. Below 80 columns the mark is `PROD`. A theme draws it as a solid block.
- **A folder waiting to be registered** is listed with the projects. Open it to review it.
- **Figures** come from the saved requests and the audit log. "Today" starts at midnight on your clock. An operation that was approved but refused before it started counts as failed.
- **Alerts.** First the requests whose outcome is unknown, then the failures of the last 24 hours: at most three of the two, then a count. Below them, one line is for requests that expire within 5 minutes. One request is named, with its operation, project and minutes left; on a narrow screen the words shorten, such as `expires: terraform.plan shop-infra` or `4m: PROD terraform.apply website`, and a long project name is cut. Two or more are counted, marked `PRODUCTION` if any of them is on production.
- **An unknown outcome stays for 7 days.** No later run clears it: one that succeeds does not say what the unknown one did. In one rare case it goes sooner, when the outcome reached the audit log but the request could not be saved with it; see [known limits](../security/known-limits.md). Check the real state yourself. After 7 days it is still in the history, but no longer an alert.
- **"The audit log is nearly full; assistants cannot propose"** is shown below the alerts and does not take the place of one. See [below](#when-the-audit-log-is-nearly-full).
- **Below 80 columns** the figures and the last operation are left out. In a very small window other parts go too, before the selected row does. The key hints at the bottom, then a message such as the name of a theme, make way before an alert loses its name: the help still lists the keys, and a message first takes rows from the table. A prompt being typed stays whole. Alerts that do not fit even so become one line, such as `! unknown 1, failed 1, expiring 3`. Only a window with a single line for them and the selected row shows the row alone, and below 38 columns the line is cut. When there are no figures, the screen says `Figures and alerts not available:` and the reason; where the reason does not fit, the line is `! figures and alerts not available`.

If the saved requests or the audit log cannot be read in full, the console says why and shows no figures and no alerts. The lists still work if the requests can be read. The figures are read from at most 10,000 saved requests, 64 MiB of them, and 64 MiB of audit log. Requests that were cancelled, rejected or left to expire do not count, nor do those still waiting, so an assistant cannot use up that room with them. Requests that ran are opened only while there is room, the latest first; for the others the audit log stands in. Every request adds to the audit log, so an install used for long enough can reach that limit.

The lists and the history refresh every 30 seconds. A review, a prompt and the approval do not. The selection stays on the same project or request when others appear. If the selected one is gone, enter and `r` do nothing until you move.

Colour is off when `NO_COLOR` is set or `TERM` is `dumb`. Every mark is also text.

## Themes

Press `t` to go to the next theme. The console remembers it.

`opsforge` (the default, in the website's dark colours), `opsforge-light`, `dracula`, `nord`, `gruvbox`, `solarized-dark`, `solarized-light`, `catppuccin` (Mocha), `tokyo-night`, `one-dark`, `monokai` and `terminal`, which keeps your terminal's own colours and background.

- A theme paints the projects, requests, history and help screens, background included. **The review and the unprotected alert always keep your terminal's colours**, as does `opsforge approve`.
- `OPSFORGE_THEME=nord opsforge` chooses one for that run. `t` still works; the variable wins again at the next start.
- Themes need 24-bit or 256 colours (`COLORTERM=truecolor`, or a `TERM` with `256color`). With fewer, the console looks like `terminal`. With 256, each colour is the nearest one that is still as readable.
- The text cursor in a prompt keeps your terminal's cursor colour, which can be faint on a theme much lighter or darker than the terminal.

## When the audit log is nearly full

At 48 MiB of audit log, OpsForge refuses what an assistant proposes. An assistant can still cancel its own waiting requests, at most 16. You can go on approving, rejecting and registering folders until 64 MiB; above that the log cannot be read and nothing runs.

If a run dies while the log is that full, the assistant sees its request as `pending` until you next open the console or approve something. That records it as `unknown`.

To let assistants propose again, start a new log:

1. Stop the assistants. Let no operation run and no request wait.
2. Move `audit.log` and the `requests` folder out of the [state folder](../reference/files-and-limits.md). Keep them: they are your record, and saved requests hold file contents.
3. Open `opsforge`. New ones are made.

The history and the alerts start empty, so look at any unknown outcome first. Earlier plans and builds no longer count: plan or build again. If you move only the log, the old requests count against the 10,000 that the figures are read from.


| Key | Does |
|---|---|
| arrows or `h j k l` | Move; `l` or enter opens, `h` or esc goes back |
| `a` | Approve the request on screen. Only from the review |
| `r` | Reject with a reason |
| `n` | Register a folder, from the project list. `.`, `~/` and paths from the current folder work; a folder that cannot be a project is refused before the name is asked |
| `H` | History |
| `t` | Next colour theme |
| `?` | Help |
| `q` | Quit |

A rejection reason stays on your machine: it is not returned to the assistant.

## What has been run

- Linux: open a project, open a request, approve with `a`, in the end-to-end checks.
- macOS and Linux, on a pseudo-terminal in the tests: the terminal and cursor are restored after quit, Ctrl-C, an error, SIGTERM and SIGHUP, and before the approver starts.
- macOS, in a real terminal, by hand, on 2026-12-28 with 0.0.2: the themes, registering a folder, approving with `a` and Touch ID, rejecting with a reason, and the history.
- **Not recorded from a real terminal:** the figures and alerts.
