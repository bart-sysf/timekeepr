# TimeKeepr roadmap

The roadmap splits the work up to the first public release into milestones. Each milestone is planned separately, delivered as its own pull request (or a small series), and leaves an application that builds, passes its checks and runs. Versions come from semantic-release, not from milestones. The product rules are in [SPEC.md](SPEC.md).

The order puts a working, testable slice first: a running shell, then login, then the data needed to register work, then registration itself. The week view and agent access come before billing and reporting, so real entries exist to test those against.

## Milestones

| # | Milestone | Outcome | Status |
|---|---|---|---|
| M0 | Foundations | One container serves an empty, themed, bilingual shell and reports healthy | Done |
| M1 | Platform and access | Operators provision users and organizations; members log in and switch organizations safely | Done |
| M2 | Catalog | Customers, projects, work types with billability rules, and frequent routes are managed | Done |
| M3 | Registration | Time and mileage are registered, searched, edited, exported, backed up and restored | Done |
| M4 | Week view | Spreadsheet-speed week grid on desktop and a day view on mobile | Done |
| M5 | Agent access | API tokens and MCP tools let an external agent register and correct work | Done |
| M6 | Billing | Outstanding billable work is selected, exported, processed and reopened | Done |
| M7 | Reports | Period reports, mileage trip log, annual targets and the overview page | Done |
| M8 | Hardening and release | Definition of done met; ready for the first public release | Done |

### M0 — Foundations

- Go module with Chi, `cmd/timekeepr`, configuration from environment, structured logging, graceful shutdown, `/healthz` and `/readyz`.
- SQLite setup (foreign keys, WAL, busy timeout), embedded Goose migrations and sqlc, with a first trivial migration.
- Vue 3 + TypeScript + Vite + Vue Router SPA in `web/` with Tailwind, embedded in the Go binary; dev proxy to the Go server.
- Impeccable design context: visual direction for a compact, data-dense business app; semantic light and dark tokens; EN/NL dictionaries; an app shell with theme and language switching.
- OpenAPI skeleton, the error envelope and API test structure.
- Multi-stage Dockerfile (non-root), `compose.yaml` with a `/data` volume and health check, CI (Go and frontend checks, image build and smoke test), semantic-release, `CONTRIBUTING.md`, `SECURITY.md`, and the exact development commands in `AGENTS.md`.

**Acceptance:** A fresh checkout builds and tests with the documented commands. One container starts with a persistent SQLite database and passes its health check. The shell works in light and dark themes and in English and Dutch, reviewed with Impeccable.

### M1 — Platform and access

- CLI: owner bootstrap, users, organizations, memberships, disable and archive, safe user deletion and owner recovery. `org delete` moved to M3, together with `backup create`.
- Password authentication, sessions, CSRF and origin checks, login rate limiting, logout, current user and preferences.
- Organization middleware with live membership checks, the organization switcher and the no-membership empty state.
- Audit infrastructure, used for administration and security events.
- Login and shell screens in both locales and themes, reviewed with Impeccable.

**Acceptance:** The operator creates two organizations and three synthetic users, one of them in both organizations, through the CLI. Users log in and see only their organizations. No provisioning route exists. Disabling a user or removing a membership ends access immediately. Cross-organization requests fail in automated tests.

### M2 — Catalog

- Customers, projects (time and mileage defaults), work types, per-project work-type billability overrides, and frequent routes, with archiving rules.
- Billability resolution service with the full precedence table tested.
- REST routes, OpenAPI schemas and screens (Customers, Projects, Settings for work types and routes) in both locales and themes, reviewed with Impeccable.
- Audit of master-data changes.

**Acceptance:** A member sets up a customer with a billable project and an internal non-billable project, overrides one work type's billability on a project, and saves two routes. Archived items stay visible on existing data but can't be chosen. Cross-organization references fail in the database and the services.

### M3 — Registration

Delivered in three parts: M3a registration API, M3b Entries screen, M3c backups and organization deletion.

- Time entries by duration and by start/end with DST handling; mileage entries with exact kilometer conversion; atomic combined registration; return-trip toggle and route selection.
- Entry lifecycle: billability persistence and reset, versions with optimistic concurrency, soft delete, entry history, the processed-lock foundation, idempotent creates.
- Entries screen: quick entry, list with text search, filters, sorting and pagination, edit, duplicate, delete; mobile-friendly form and list. Reviewed with Impeccable.
- Detailed CSV export with formula-injection protection.
- `backup create` and the documented restore procedure, demonstrated with synthetic data.
- `org delete` (moved from M1): it purges an organization's data, so it arrives with backups.

**Acceptance:** 2h 30m by duration and 09:00–11:30 by start/end both store 150 minutes. A start time in a skipped DST hour is rejected. Mileage registers alone and with time; a failed combined registration creates neither. Explicit false and true override the opposite defaults; changing project rules doesn't change existing entries. Concurrent edits produce a conflict instead of a lost update. Search finds entries by description, route and project name. The CSV export matches the stored values. A backup restores with intact records. From here, daily registration can move off the spreadsheet once the server is deployed.

### M4 — Week view

- Impeccable-led design of the week grid and the mobile day view before implementation.
- Week API and grid: project/work-type rows plus mileage, day columns, totals, keyboard navigation, create from an empty cell, edit a single-entry cell, open multi-entry cells, carry rows over from the previous week.
- Mobile day-by-day view with week totals.

**Acceptance:** A full week of synthetic work is entered from the keyboard on desktop without opening a separate form except to give descriptions. The same week can be reviewed and extended on a 360 px wide screen. Totals match the Entries list. Reviewed with Impeccable in both themes and locales.

### M5 — Agent access

Delivered in two parts: M5a API tokens, M5b MCP and agent read services.

- API tokens with the `agent` and `agent-reports` presets; Settings screen to create, view once and revoke.
- `/mcp` with the curated tools from the spec, sharing services and checks with REST; idempotency on creates.
- Summary and outstanding-work read services for API and MCP.
- Integration guide with client configuration, tool schemas, errors and agent guidance; `docs/compatibility.md` with the clients actually tested.

**Acceptance:** With an `agent` token, an external client discovers projects and routes and registers 150 minutes plus a 64 km trip with different billability. The entries appear in the UI immediately. Retrying the same request creates no duplicate; a changed payload with the same key fails. A revoked token, a removed membership and cross-organization requests fail. The agent can search and correct its owner's unprocessed entries and read permitted totals. The tested client, SDK and protocol versions are recorded.

### M6 — Billing

Delivered in two parts: M6a billing API, M6b Billing screen.

- Billing workspace with filters, grouping, selection (including all matching a filter), totals and CSV export.
- Independent processing and reopening of time and mileage, all-or-nothing bulk changes with expected versions, idempotent processing and audit.
- Processed-record lock enforced across UI, REST, MCP and CLI.
- Reviewed with Impeccable.

**Acceptance:** A user selects a customer's outstanding work, exports it and marks it processed. Time can be processed while mileage from the same day stays outstanding. Processed entries can't change until reopened, and processing and reopening are audited with actor and time. Non-billable work can't be processed but stays in business totals. A stale selection is rejected without changing anything.

### M7 — Reports

Delivered in two parts: M7a reports API, M7b Reports screen and Overview.

- Monthly and annual overview, customer/project, work-type, user, billing and utilization reports.
- Mileage trip log per user and period with monthly totals and CSV export.
- Optional annual hours targets per member and year.
- Overview page and grouped exports, reviewed with Impeccable.

**Acceptance:** Reports include archived projects and former members, exclude deleted entries and reconcile exactly with the detailed records. The trip log for a year lists every business trip with date, origin, destination, purpose and distance, billable or not, and its total matches the mileage total. Targets are optional and per member and year. No money or invoice fields exist anywhere.

### M8 — Hardening and release

Delivered in three parts: M8a private-server deployment, M8b automated release gates, M8c audit and release.

M8a, private-server deployment:

- `deploy/compose/` runs a published image with SQLite, with backups in a host directory.
- A verified backup before every schema upgrade.
- Deployment and upgrade guides, and a CI check of the deployment compose file.

M8b, automated release gates:

- A browser smoke test of login and time registration against the real server.
- A test that every organization-scoped route refuses a non-member.
- A CI upgrade from the previous release image: existing data, graceful shutdown and container replacement.
- Dependabot updates with the same CI checks, and `pnpm audit` of the web runtime packages.
- Generated third-party notices with a license allowlist.
- A check against committed databases, backups and env files.

M8c, audit and release:

- Accessibility, mobile, locale and theme audit with Impeccable.
- README, deployment, security, integration and roadmap updated for the finished product.
- A review for personal data and secrets.
- The go-ahead for the first public release, with maintainer approval.
- Rate limits for API token requests over REST and MCP.

**Acceptance:** An independent operator can deploy from the documentation without private services or email, provision users, register time and mileage manually and through an MCP client (the Go SDK client in CI), prepare billing, report annual totals and back up and restore data. CI passes. Publishing the repository's images happens only with maintainer approval.

## After the first public release

- Kubernetes: a Helm chart for one replica on SQLite with a persistent volume
- MySQL/MariaDB as an alternative database
