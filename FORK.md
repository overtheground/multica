# About this fork

Upstream base: **v0.14.2** (merged in `sync/2026-12`).

This repository is a fork of [multica-ai/multica](https://github.com/multica-ai/multica)
for one self-hosted instance. It is distributed under the unchanged Multica
License (`LICENSE`, `NOTICE`); the product is built on Multica. The files
listed below were changed or added by this fork. Everything else is upstream.

## Changes: task-status notifications in the agent's Telegram chat (MUL-11)

When an agent run on an issue ends with the issue in `blocked`, `in_review` or
`done`, or a non-agent actor moves an issue to a `done` status, the agent the
member subscribed to writes them a short message. The message goes into the
member's canonical private chat with that agent and is delivered to the
private Telegram chat with the same bot. Replies, including replies to old
notifications, carry the exact stored text back to the agent. An ordinary
follow-up stays exactly as the member wrote it: the notification is already
the agent's own previous message in that chat. The feature is
off for everyone until a member enables it for their own account:
`multica user task-notifications enable --agent <name>`, or
`PUT /api/task-status-notifications`.

The flow:

| Step | Where |
| --- | --- |
| Capture: triggers write durable events in the same transaction as the change | `server/migrations/573_task_status_notification.*`; judged by result status since `583_task_status_notification_result_status.*` |
| Indexes, one per migration | `server/migrations/574`–`582` (`581_…session_idx` is no longer read by any query; it stays because deployed databases applied it) |
| Decide: settle window, staleness, dedup, rate limit, route checks | `server/internal/service/task_status_notification.go` |
| Compose: a hidden event input plus a chat turn of the agent | same file, `EnqueueTaskStatusNotificationTurn` |
| Finalize: the agent's reply and the outbox row commit together | `server/internal/service/task.go`, `CompleteTaskWithTransition` |
| Deliver: durable outbox, lease, 429, unknown and refused outcomes, ledger | `server/internal/integrations/telegram/notification_delivery.go` |
| Reply context: canonical text for a reply to a notification | `server/internal/integrations/telegram/notification_context.go`, `resolvers.go` |
| Chat history for a run that cannot resume its session: the claim ships the stored conversation, the daemon renders it only without a resumed session (MUL-14) | `server/internal/handler/chat_prompt_history.go`, `daemon.go`, `agent.go`; `server/internal/daemon/prompt.go`, `types.go` |
| `multica chat history` omits the hidden event input | `server/internal/handler/chat_history.go` |
| Streaming path skips notification turns | `server/internal/integrations/telegram/outbound.go` (`resolveTarget`) |
| Hidden input kind | `server/pkg/protocol/messages.go`, `server/internal/handler/chat.go`, `server/pkg/db/queries/chat.sql` |
| Subscription API | `server/internal/handler/task_status_notification.go`, `server/cmd/server/router.go` |
| Worker wiring | `server/cmd/server/main.go`, `server/internal/handler/handler.go` |
| CLI | `server/cmd/multica/cmd_user_notifications.go` |
| Queries | `server/pkg/db/queries/task_status_notification.sql`, `workspace_delete.sql`, generated code in `server/pkg/db/generated/` |
| Index cleanup registry | `server/cmd/migrate/main.go` |

Telegram transcripts are now readable by agents: `SurfacePersistsTranscript`
includes Telegram (`server/internal/daemon/execenv/channel_type.go`). This part
is daemon-side. It takes effect only on daemons built from this fork; a stock
daemon still tells the agent that Telegram history is unreadable.

The chat history a fresh run starts from (`chat_history` on the claim) is
likewise rendered only by a daemon built from this fork. A stock daemon
ignores the field: its turns still resume their session as before, but a run
that starts without one sees only the new message.

Tests:

- `server/internal/handler/task_status_notification_test.go`
- `server/internal/handler/chat_prompt_history_test.go`, a row in
  `chat_history_test.go`
- `server/internal/integrations/telegram/notification_context_test.go`
- `server/internal/daemon/prompt_task_status_notification_test.go`
- rows added to `server/internal/daemon/daemon_test.go`, `prompt_test.go`
  and `workspace_delete_manifest_test.go`

## Dropped: one Telegram status message per turn (MUL-32)

Removed in the v0.14.2 sync: `stream_status.go` and its tests are gone.
Upstream shows run progress in Telegram itself
(`server/internal/integrations/telegram/outbound_progress.go`), so the fork no
longer carries its own status message. No schema change was involved.

## Taking upstream updates

1. Fetch upstream and merge it into a new branch. Do not rewrite published
   branches.

   ```
   git remote add upstream https://github.com/multica-ai/multica   # once
   git fetch upstream
   git switch -c sync/<date> <current deploy branch>
   git merge upstream/main
   ```

2. Migrations: this fork's files 573–582 are applied on the production
   database, and 583 is once this build is deployed. Never rename, renumber, delete or edit them, and never reuse
   their names or numbers: `schema_migrations` records the full file name, so
   a renamed file runs again and a deleted one leaves an orphan row. Fix
   schema by adding a new migration after the last one. If upstream adds
   files with the same numbers, keep both: each is recorded by its full name,
   so upstream's apply as new versions. Pairs sharing a number today (fork /
   upstream): 573–582 as listed in `migrations_lint_test.go`, and
   `583_task_status_notification_result_status` / `583_runtime_profile_add_muse`,
   `584_task_context_usage` / `584_quick_action_optional_target`,
   `585_agent_fresh_session` / `585_issue_workflow_owner`. Verify the upgrade on a database that
   already holds this fork's migrations before deploying. Keep each concurrent
   index in its own file with its entry in `concurrentIndexCleanups`
   (`server/cmd/migrate/main.go`).
3. Regenerate queries with `make sqlc` (sqlc v1.31.1), then `go build ./...`.
4. Run the checks against a disposable database
   (`DATABASE_URL=... go run ./cmd/migrate up` first):

   ```
   cd server
   go test ./internal/handler/ -run 'TestTaskStatusNotification|TestWorkspaceDeletion|TestChatPromptHistory|TestGetChatHistory' -count=1
   go test ./internal/integrations/telegram/ ./internal/service/ ./internal/daemon/... ./cmd/migrate/ -count=1
   go test ./... -count=1        # full backend suite before deploying
   ```

   `cmd/multica` tests must run outside a Multica agent task directory: the
   task marker switches the CLI into agent mode.
5. Hot spots to re-read after a merge:
   - `CompleteTaskWithTransition` and `writeChatCompletionOutcome` in
     `service/task.go`;
   - `enqueueChatTaskTx`: keep the lock order session → agent → binding →
     generation in `EnqueueTaskStatusNotificationTurn`;
   - Telegram `resolveTarget` and `sessionBinder`;
   - the chat branch of `buildClaimedTaskResponse` (`handler/daemon.go`) and
     the resume gates before `BuildPrompt` in `daemon/daemon.go`: history is
     rendered exactly when `PriorSessionID` is empty or
     `PriorSessionResumeUnavailable` is set;
   - the workspace deletion manifest.

## Deploying a specific version

1. Build the backend image from a commit: `docker build -t multica-backend:<sha> .`
2. Back up the database before the first start.
3. Point only the backend service at that image. The entrypoint applies
   migrations on start. The web image can stay on its current version.
4. Roll back by switching the image back. The migrations here only add
   tables, functions and triggers, and have `down` files. To stop the
   feature without a deploy, disable every subscription: the triggers write
   nothing while none is enabled.

## Local desktop refresh and MCP guard

- Includes MUL-27 (`36400b5e8`): reject workspace MCP replacements without a command or URL, preserving existing connections.
- Desktop toolbar adds Reload page immediately after the sidebar toggle (`window-toolbar.tsx`, label `layout.window.reload`). It reloads the renderer and clears its in-memory query cache; server-side agent runs continue. Unsaved form edits may be lost, as with a browser reload. The toolbar clearance is 236px (was 200px) to fit the fourth button; `desktop-layout` tests follow it.
- Based on `5e744988`, retaining notification migrations 573–583 unchanged.

## v0.6.3 migration identity

The upstream uniqueness lint permits only the nine exact historical filename pairs
from the independent fork/upstream 573–582 allocations. All SQL files remain
unchanged; new collisions still fail. Never renumber either side after deployment.

## Telegram notification attachments (MUL-49)

The task-status notification outbox now performs the same object-storage to
Telegram attachment hop as member-triggered replies, after committing the
canonical text delivery. The completion transaction already binds files before
marking the notification pending; no new schema or upload protocol is needed.
Per-file Bot API outcomes are logged separately from the text outbox state.
File sends with uncertain outcomes are not retried, and a process crash during
this final hop can still leave files undelivered.

`scripts/local-tts/` contains the opt-in local Piper Irina +2 reply helper and
its activation/verification contract. The independent MUL-46 `sendVoice` patch is included in this deployment.

## Optional Telegram voice replies (MUL-46)

An agent may upload an OGG/Opus file named `*.voice.ogg` with
`multica attachment upload`. For `audio/ogg` or `application/ogg`, the Telegram
adapter sends it using `sendVoice`. Encode Opus at 48 kHz mono before uploading.
Ordinary OGG/MP3 attachments retain their existing audio-player behavior.
A definite Telegram 400 rejection falls back to a document; ambiguous errors
are not retried. This changes no agent settings and enables no automatic TTS.
Issue attachments do not route to a chat: the upload must run in the chat task
that owns the reply. Activation requires an explicitly approved backend deploy;
there are no migrations or restarts as part of the test.

## Editable workspace MCP JSON

Human owners and administrators may explicitly read one saved MCP configuration
through `GET /api/workspaces/{id}/mcp-servers/{serverId}/config`. Agent actors and
ordinary members cannot use this endpoint. Lists and assignment responses still
omit configurations. The response is `Cache-Control: no-store`; the editor
fetches it on demand with zero query-cache retention and opens in JSON mode.
Closing the editor clears its selection. A failed read never opens a blank
replacement. Existing bindings and arbitrary configuration fields are preserved.

Agent-secret encryption (upstream migration 759, `server/internal/agentsecret`)
is supported in both modes. With encryption on, a library entry lives in
`workspace_mcp_server.config_sealed` and `config` is NULL; the endpoint opens it
with `workspaceMcpServerRowConfig`, and create/update store through
`sealWorkspaceMcpServerConfig`, the same path as upstream's own writes. With it
off (the production setting) the plain `config` column is read and written. A row
written before encryption was enabled still reads as stored. The route also sits
behind `RequireHumanActor`, as the write routes do. Tests:
`TestGetWorkspaceMcpServerConfig_BothSecretModes`,
`TestGetWorkspaceMcpServerConfig_AdminOnly`.

## Concealed MCP configuration

Saved configuration fields and JSON are not rendered until the user presses
the eye button. Opening a dialog or changing editor tabs conceals them again.
Hiding the configuration keeps the draft intact; parser errors never echo
fragments of JSON. This protects incidental screenshots/accessibility reads,
while the explicit admin configuration API retains its existing authorization.

## Usage dashboard on top of the upstream one (MUL-120, MUL-189, MUL-197)

The fork's blocks sit on upstream's v0.14.2 page (tabs, squad filter, plan
history limit) and use its query layer (`dashboardOptions`: history-limit keys,
`squad_id`). Upstream shows no per-model, per-task or context breakdown, so
nothing of ours was dropped for duplicating it.

| What | Where |
| --- | --- |
| "1d" is the rolling last 24 hours, drawn per hour (`hours=24`); presets read 24H / 7D / 30D ... | `setDashboardWindow` in `packages/core/api/client.ts`, `dashboard-shared.tsx`, `use-range-label.ts`, `bucketKey` in `utils.ts` |
| Any number of days (field in the period menu, up to the longest offered range and the plan limit) | `TimeRangeFilter`, `parseCustomDays`, `effectiveRange` (`history-range.ts`) |
| Models card, Top tasks card, token Share column in the leaderboard | `token-breakdown-card.tsx`, `aggregateModelTokens` / `formatShare` in `utils.ts`, `leaderboard.tsx` |
| Peak and average context per agent, per-day peak | `context-card.tsx`, `context-utils.ts` |
| Queries | `dashboardUsageByIssueOptions`, `dashboardContextOptions` in `packages/core/dashboard/queries.ts` |

The by-issue and context endpoints have no squad scope. With a squad selected,
the Top tasks and Context cards are hidden (Models stays: it is derived from the
squad-scoped daily series), so a squad view never shows workspace-wide figures.
The custom-days field and `hours` window respect upstream's plan history limit.

## Agent runs and the minimum role (v0.14)

A task token authenticates as the runtime owner, but its workspace role is the
lowest among the runtime owner, the agent's owner, the person who triggered the
run and the member accountable for it; a run nobody triggered is capped at
member (`server/internal/middleware/task_run.go`). What that means for our own
surface:

- `multica agent update --fresh-session-per-run / --context-cap-tokens` from an
  agent run uses the ordinary manage-agent check. It now passes only when the
  capped role is owner/admin, or the run acts as the target agent's owner alone.
  A run triggered by a plain member, or by nobody (autopilot, webhook, system),
  gets 403. Test: `TestAgentRunMinimumRole_ManagesAgentSessionSettings`.
- `multica user task-notifications` and `/api/task-status-notifications` refuse
  agent runs by design (`requireMemberActor`); the minimum role changes nothing.
- `GET .../mcp-servers/{id}/config` and `mcp_config` in agent reads were never
  available to agent actors.
- The dashboard, context and chat-context endpoints and `multica chat
  history/thread` need workspace membership only (the last is bound to the run's
  own chat session), so they work for any capped role except guest.

## Changes: context size of agents and chats (MUL-197)

The daemon records, per run, the context the model received on each call
(input + cache read + cache creation tokens): peak, sum, call count and the
last value. It is stored in `task_context_usage` (migration 584) through
`POST /api/daemon/tasks/{id}/context`. Claude Code only; other backends report
nothing. The Usage page gets a "context size" card (peak / average per agent,
peak per day, highlight above a threshold, 200k by default, stored in the
browser), and an open chat shows "ctx 142k" next to its title, refreshed on
every `chat:done`.

| Step | Where |
| --- | --- |
| Per-call capture | `server/pkg/agent/claude.go` (`recordClaudeContext`), `agent.go` (`ContextStats`) |
| Report | `server/internal/daemon/client.go`, `daemon.go` |
| Store and read | `server/internal/handler/context_usage.go`, `server/pkg/db/queries/task_usage.sql`, `migrations/584_*` |
| API | `GET /api/dashboard/context/{by-agent,daily}`, `GET /api/chat/sessions/{id}/context` |
| UI | `packages/views/dashboard/components/context-card.tsx`, `packages/views/chat/components/chat-context-badge.tsx` |

## Changes: session policy per agent and run context size (MUL-207)

An issue run resumes the newest session of the same (agent, issue). Two agent
settings change that: `fresh_session_per_run` always starts a new session (the
workdir is still reused), and `context_cap_tokens` drops the session once the
newest reported context of that agent and issue is above the cap. Both are off
by default. `multica agent update <id> --fresh-session-per-run[=false]
--context-cap-tokens N` (0 clears). Run listings (`multica agent tasks`,
`multica issue runs`, JSON) carry `context_tokens`.

| Step | Where |
| --- | --- |
| Columns | `server/migrations/585_agent_fresh_session.*` |
| Resume decision | `server/internal/handler/daemon.go` (claim), `context_usage.go` (`sessionDropped`) |
| Settings API and CLI | `server/internal/handler/agent.go`, `server/cmd/multica/cmd_agent.go` |
| `context_tokens` in runs | `server/internal/handler/context_usage.go`, `server/pkg/db/queries/task_usage.sql` |
