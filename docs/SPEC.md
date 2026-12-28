# TimeKeepr specification

This document defines what TimeKeepr does and the architecture it uses. It is the source of truth for product rules; the milestone plan is in [ROADMAP.md](ROADMAP.md) and the contributor guide in [AGENTS.md](../AGENTS.md). Material changes to scope or business rules need maintainer approval and are made in this file.

## 1. Product vision and scope

TimeKeepr is a lightweight, self-hosted application for registering business time and mileage, preparing billing summaries and keeping historical records for business administration. It replaces a simple spreadsheet rather than competing with enterprise workforce management or accounting systems.

Its primary workflows are:

- Quickly enter hours and business mileage, manually or through an external agent.
- Organize entries by customer, project, work type and organization member.
- Automatically distinguish billable and non-billable work while keeping manual control.
- Find outstanding billable time and mileage and mark them processed after handling them elsewhere.
- Retrieve period and annual reports of all business activity, billable or not, including a complete trip log of business mileage driven with a privately owned vehicle.

The default experience is optimized for a sole proprietor, while several users and organizations are supported without architectural changes. The default installation runs without email, external identity providers, separate database servers or paid services.

### 1.1 Explicit exclusions for the first public release

No financial rates, amounts, currencies, revenue calculations, taxes or VAT, mileage allowances or deduction amounts, invoice numbers, invoice generation, payments, accounting integration, payroll, employee leave, task management, approvals or draft entries, live timers, GPS tracking or route calculation, business-vehicle administration (vehicle register, odometer readings, private trips), native mobile apps, offline synchronization or data import. No self-service registration, password reset, account activation, email, invitations, SSO or per-organization roles. No instance administration web UI. No external AI service is required; external agents connect through the API or MCP.

CSV **export** is included. Past dates can be entered through normal registration. An installation starts empty; there is no migration from other systems.

## 2. Organizations, users and access control

### 2.1 Instance ownership and membership

An installation has one designated instance owner account and may contain several organizations. Users belong to zero, one or more organizations. All members of an organization have equal business permissions.

The owner provisions users and organizations through a CLI run by the installation operator. CLI access relies on OS or container access to the application and database; anyone with that access is already trusted to administer the instance. Provisioning is never exposed through HTTP or MCP. The owner has normal business permissions only in organizations where they are a member; ownership grants no cross-tenant access.

Within their organizations, members view and manage customers, projects, work types, frequent routes, entries (including other members' entries), processing, reports and business settings. They manage their own API tokens and personal preferences. They cannot create organizations or users, change memberships, set passwords or manage other users' tokens. Members edit the organization timezone; its name and slug stay operator-managed. Entries record both the member who did the work and the actor who created or changed the record.

### 2.2 Instance administration CLI

A Go CLI in the same executable. Indicative command surface:

```text
timekeepr admin init
timekeepr user create --username alice --display-name "Example User"
timekeepr user list
timekeepr user set-password alice
timekeepr user disable|enable|delete alice
timekeepr org create --name "Example Company" --slug example --timezone Europe/Amsterdam
timekeepr org list
timekeepr org archive|restore|delete example
timekeepr org add-user|remove-user example alice
timekeepr backup create --output /backups/timekeepr.sqlite
timekeepr backup restore --input /backups/timekeepr.sqlite
```

- `admin init` creates the single owner without a default password and refuses to create a second owner or overwrite one. Document an operator-only owner recovery procedure. The last usable owner account cannot be removed.
- Passwords are read through a non-echoing prompt or a documented secure input for automation (such as stdin), never from command arguments, and never printed. The CLI uses the server's password hashing code.
- A created, enabled account is usable immediately. A user without memberships can log in but sees no business records.
- Disabling an account, removing a membership or resetting a password revokes the affected sessions and tokens. Every access check also evaluates live account and membership state.
- Records with history are archived or disabled by default. A user can be deleted only when no retained business or audit record references them. Organization deletion is an explicit, destructive, operator-only operation that requires confirmation and a verified backup and purges the organization's data as documented. Routine archive or membership removal never cascades. An archived organization accepts no writes; members can still review and export its records.
- `org delete` works only on an archived organization; it writes and verifies a fresh backup first, then purges the organization's business data, memberships and audit events, and keeps one operator audit event recording the deletion.
- CLI writes use the server's validation, transactions and audit, and can run alongside the server safely.

### 2.3 Authentication

Username and password; no email. Usernames are globally unique (case-insensitive canonical form); display names are separate. No sign-up, password change or reset UI. Provide login, logout, a current-user endpoint and secure sessions.

Passwords use Argon2id with random salts and documented, benchmarked parameters; store only encoded hashes. Sessions use random opaque tokens stored as digests, rotated at login, with expiry and revocation. Cookies are HttpOnly, Secure in production and SameSite=Lax or stricter. State-changing cookie-authenticated requests need CSRF protection and origin validation. Login errors don't reveal whether an account exists, and login attempts are rate limited. Session lifetime is configurable with sensible defaults. No default credentials.

## 3. Domain model and business rules

### 3.1 Customers and projects

A customer belongs to an organization and has a name, optional notes and an active or archived status. A project belongs to one organization and optionally to a customer; a project without a customer is internal work. Every time and mileage entry requires a project; the customer is derived from it, never stored separately.

Projects have independent default billability flags for time and for mileage. Defaults are not prohibitions: a non-billable project can contain billable entries. Archived customers and projects stay visible on historical records and reports but can't be chosen for new entries. A customer can be archived only after its active projects are archived, or by an explicit transactional archive of those projects. A project can't move to another organization, and its customer can't change once it has entries; create a replacement project instead. Renaming is allowed and audited; reports use current names. Active customer names are unique per organization and active project names are unique per customer, with internal projects as their own group; archived records don't block a name.

Internal projects normally default to non-billable. An explicit billable override on a customerless project is allowed; such entries appear in billing under an internal/no-customer group and are never dropped.

### 3.2 Work types

Work types belong to an organization and are available in all of its projects. Each has a name, optional description and an active or archived status; examples are Development, Meetings, Administration and Research. Active names are unique per organization (case-insensitive).

A project may set a time billability override per work type. Without an override, the project's time default applies. Work types themselves are never globally billable or non-billable.

Archiving a work type prevents new entries with it; existing entries keep their reference and stay reportable. Editing an entry's description doesn't require reselecting an archived type, but changing the project or type validates current availability.

### 3.3 Billability resolution

For time entries, the first applicable value wins:

1. An explicit entry-level override, including an explicit false.
2. The project's override for the entry's work type, if set.
3. The project's time default.

For mileage entries, the explicit entry override applies, otherwise the project's mileage default.

Persist both the resolved boolean (`is_billable`) and the nullable explicit override (`billable_override`). Historical entries are not recomputed when project rules change. On an unprocessed entry, changing only description, date, duration or distance keeps its billability. Changing the project (or, for time, the work type) recomputes the default when there is no explicit override. An explicit override stays until the actor changes or clears it; clearing it resolves against current rules. A reset-to-default action re-evaluates any entry deliberately. The server validates every change; UI previews are informational.

| Project time default | Work-type override | Entry override | Resolved |
|---|---|---|---|
| Billable | Inherit | Inherit | Billable |
| Billable | Non-billable | Inherit | Non-billable |
| Non-billable | Billable | Inherit | Billable |
| Non-billable | Inherit | Billable | Billable |
| Billable | Billable | Non-billable | Non-billable |

Non-billable doesn't mean non-business. All active, non-deleted time and mileage entries count toward business totals, including internal and processed work. TimeKeepr stores business activity only and doesn't determine tax deductibility.

### 3.4 Time registration

A time entry has an organization, performing user, project, work type, work date, duration, description, resolved billability, processing state and provenance.

Two input methods:

- **Duration:** hours and minutes (for example 2h 30m).
- **Start/end:** local start and end times on the work date. The end may fall on the next day for overnight work.

Duration is stored as an integer number of minutes and is the source of truth for all totals. It must be positive, at most 1,440 minutes (24 hours), and the description must be non-empty after trimming.

Start/end entries also store the local start and end times (`HH:MM`), whether the end is on the next day, and the IANA timezone used. The server derives the duration from these values in that timezone:

- A local time that doesn't exist because of a daylight saving change is rejected with a clear error.
- A local time that occurs twice resolves to its first occurrence. The UI shows the computed duration before saving, so the user can switch to duration mode if that is wrong.
- A request can't supply both a duration and start/end times.

An overnight entry belongs entirely to its work date; users split entries themselves when they want different attribution. Overlapping entries for the same person are allowed; the UI may show a non-blocking warning. No live timer.

Each organization has an IANA timezone that sets the default work date. A work date is a calendar date, not a timestamp; reports group by it. Changing an organization's timezone affects only defaults for new entries. Members may register entries on behalf of another active member; the default is the current user. Agent tokens register only for their owner.

### 3.5 Mileage registration

Mileage records business trips made with a privately owned vehicle. A mileage entry has an organization, performing user, project, work date, distance, purpose, origin, destination, billability and processing state. Distance is a positive integer number of meters, shown in kilometers. Kilometer input accepts up to three decimals; more precision is rejected, not rounded. Origin and destination are required free text, because the mileage report must be usable as a complete trip log. No rates or amounts. All registered mileage is business mileage, billable or not.

Mileage is registered on its own or together with time. A combined registration creates one time entry and one mileage entry in a single transaction; both succeed or neither is created. The records are not linked afterwards: they are edited, processed and deleted independently. Several mileage entries may exist on the same day.

A return trip is entered as one entry with the round-trip distance; the form offers a return-trip toggle that doubles the one-way distance, and the entry stores a return-trip flag that displays show as origin – destination – origin (for example Office – Customer site – Office).

### 3.6 Frequent routes

Members can save frequent routes per organization: a name, origin, destination, one-way distance in meters and an optional default project. Routes have an active or archived status and active names are unique per organization (case-insensitive). Choosing a route in the entry form fills origin, destination and distance (doubled for a return trip), and the project if one is set; every value stays editable. A mileage entry can be saved as a new route. Entries copy route values when created and keep no reference to the route, so editing or archiving a route never changes existing entries.

### 3.7 Processing and billing

Billing is a workflow for exporting quantities and handling them outside TimeKeepr. It never includes amounts, invoice references or payment status. Time and mileage entries each have one of three effective states:

| State | Condition |
|---|---|
| Non-billable | `is_billable = false`, no processing timestamp |
| Unprocessed | `is_billable = true`, no processing timestamp |
| Processed | `is_billable = true`, processing timestamp present |

Store `processed_at` and `processed_by` on each record, plus an audit event. Non-billable entries can't be processed.

The Billing page filters by date range, customer, project, performing user, work type (time only), entry kind and status. It defaults to unprocessed billable entries across all dates, so overdue work isn't hidden by a month filter. It shows totals of selected billable hours and kilometers, grouped summaries, descriptions and CSV export. Users select individual records or all records matching a filter (across pages, with an explicit count and confirmation). A work-type filter applies to time only and excludes mileage until cleared; the UI and API say so.

Selected records can be marked processed, and processed records can be reopened. Reopening clears the processing fields and is audited with the prior values. Processed records can't be edited, deleted or have their billability changed until reopened. Bulk operations send explicit IDs with expected versions, validate every record and run all-or-nothing; stale or ineligible selections are rejected, never partially applied. Processing is idempotent for a repeated operation key. One process or reopen request carries at most 1,000 entries. CSV export never marks anything processed.

### 3.8 Data integrity, history and concurrency

Master data is archived, not deleted. Unprocessed entries can be soft-deleted after confirmation; deleted entries are excluded from reports, search and billing. Audit history is kept and a controlled restore operation exists (UI optional in v1). Deleted entries can be restored through the API; the web app offers Undo right after deleting. Processed records are never deleted through normal CRUD. Records have stable IDs, UTC created/updated timestamps, actor and source, and a version that increases on every change. Entry edits and processing use optimistic concurrency (HTTP ETag/If-Match or an explicit expected version; stale versions return a conflict). Catalog records use the same version check as entries, and archived catalog records can't be edited until restored.

Audit events record the organization (where applicable), the actor user or trusted operator, the token where applicable, the action, the resource ID, the time and relevant before/after fields. Record creation, edits, deletion, processing and reopening, billing-rule changes and security and administration changes. Never store passwords, tokens or session secrets in audit history. Audit data is append-only through the application; it isn't tamper-proof against the host administrator. Deleting an organization is the only operation that removes audit events. Provide an entry history view; browsing the global audit log may stay a CLI capability.

## 4. User experience and localization

### 4.1 Design

A fast, accessible, data-first interface for everyday use, designed and reviewed with Impeccable. Shared tokens for typography, spacing, surfaces, borders, focus, semantic status and charts. Compact tables and forms without crowding; no decorative gradients, excessive cards or dashboard ornamentation; no marketing landing page.

**Light and dark modes from the first UI milestone.** Both themes use shared semantic tokens, not an inversion. Default to the system theme with a persistent System / Light / Dark setting, applied before first paint where practical. Every screen, chart, control, dialog and status indicator works in both. Keyboard navigation, visible focus, screen-reader labels, reduced motion and accessible contrast are required; WCAG 2.2 AA is the target and status never depends on color alone.

**English (`en`) and Dutch (`nl`) from the start.** Shared dictionaries cover navigation, validation messages, empty states, dialogs and accessibility labels. The user preference overrides the browser language; the fallback is English. Language and theme persist in user preferences, with a local preference before login. Dates, numbers and durations follow the locale (decimal comma in Dutch). The API uses canonical field names, ISO dates, integer minutes and meters and language-neutral error codes; the CSV format doesn't change with the UI language. Test both languages, especially longer Dutch labels. User-entered names and descriptions are never translated.

### 4.2 Screens

| Screen | Requirements |
|---|---|
| Login | Username and password, generic errors, language and theme access |
| Overview | Current month and year totals, outstanding billable quantities, recent entries, annual target progress |
| Week | Spreadsheet-like week grid for fast entry and review (section 4.3) |
| Entries | Unified time and mileage list, quick entry, text search, filter, sort, paginate, edit, duplicate, delete eligible entries, entry history, CSV export |
| Billing | Outstanding and processed work, grouping, independent time and mileage selection, totals, export, process and reopen |
| Projects | Create, edit and archive projects, time and mileage defaults, work-type billability overrides |
| Customers | Create, edit and archive customers and see their projects |
| Reports | Period filters, business and billing totals, breakdowns, mileage trip log, exports |
| Settings | Organization preferences, work types, frequent routes, user language and theme, own API tokens |

An organization switcher appears when more than one organization is available, and the current organization is always visible. Switching clears or refetches all organization-bound data, selections and queries. Users without memberships see a clear empty state. There is no instance administration navigation.

The quick-entry form handles time only, mileage only or both. It defaults the date and user, remembers the last valid project and work type per user and organization, offers frequent routes, shows the calculated billability and allows an explicit override. Start/end and duration modes are mutually exclusive. Duplicate copies the business input into a new unprocessed record dated today (editable), re-evaluates inherited rules, keeps an explicit override where still valid and never copies processing metadata or identity. On mobile the form is comfortable to use and wide tables have a readable alternative; there is no separate app.

### 4.3 Week view

The week view gives the speed of the spreadsheet it replaces. On desktop it shows one week as a grid: rows are project and work type combinations (plus mileage rows per project and journey (origin, destination, return trip)), columns are days, cells show the total minutes or kilometers, with row, day and week totals. Users move through cells with the keyboard. Entering a value in an empty cell creates an entry for that day and row; editing a cell with exactly one unprocessed entry changes that entry; a cell with several entries opens them in a list. Clicking or tapping a cell that holds entries opens that list, where an entry can be changed or another entry added for the same row and day. Typing a quantity into an empty cell asks only for the description or purpose; a cell holding one entry registered by start and end times opens the entry form; clearing a cell with one unprocessed entry deletes it with Undo. Rows without entries are remembered per browser. Descriptions are required, so the grid asks for one when it creates an entry. Rows from the previous week can be carried over empty. On mobile the week view shows one day at a time with the week's totals and easy day-to-day navigation. From 60rem the grid is shown; below that the day view.

### 4.4 Search

Entries can be searched by text across descriptions, mileage origin and destination, and project and customer names, combined with the normal filters. Matching is case-insensitive substring matching in v1; a full-text index is added only when performance requires it.

## 5. Reporting and exports

Reports use inclusive work-date ranges and filter by user, customer, project, work type (time only) and processing or billability state as appropriate, always within one organization. Default monthly and calendar-year views use the organization's timezone for the current date. Reports include all retained, non-deleted records, including those of archived reference data and former members.

| Report | Contents |
|---|---|
| Monthly and annual overview | Total business minutes and meters, billable and non-billable, processed and unprocessed billable |
| Customer and project breakdown | Time and mileage totals, with an internal/no-customer group |
| Work-type breakdown | Time totals by work type |
| User breakdown | Time and mileage by performing user |
| Billing overview | Outstanding and processed billable time and mileage |
| Utilization | Billable time divided by total business time; a no-data state when there is no time |
| Annual hours target | Optional target per member and calendar year: actual business minutes, target, progress and remaining hours |
| Mileage trip log | Every business trip for a user and period (normally a calendar year): date, origin, destination, purpose, distance, project and customer, billable and processing state, with per-month and period totals |

Totals are computed on the server from integers. Total business equals billable plus non-billable; billable equals processed plus unprocessed. The annual target is disabled until set; no jurisdiction's threshold is hardcoded and nothing implies compliance. The mileage trip log is a complete record of registered business mileage, regardless of billing; it contains no rates or deduction amounts. Reports are quantitative, not financial or tax advice. Utilization is billable minutes × 10000 ÷ total minutes in basis points, rounded half up in integer arithmetic (`(billable*10000 + total/2) / total`); it has no value when total minutes are 0. The trip log covers one member or, without a member filter, all members.

CSV exports include detailed records and the applicable grouped summaries. UTF-8, stable machine-readable headers, ISO dates, minutes and meters (or clearly labeled exact decimal kilometers) and documented comma-delimited escaping. Detail rows of the entry export include the entry kind and processing state, and mileage has no work type; the grouped and trip-log exports mark detail and total rows with `row_type`. The grouped export has `group` and `total` rows, the trip-log export `trip`, `month_total` and `period_total` rows. User-controlled text is protected against spreadsheet formula injection. Exports match the filtered view across all pages. Test them in common spreadsheet applications. Locale formatting belongs in the UI, not the export format.

## 6. Technical architecture

### 6.1 Stack

| Layer | Decision |
|---|---|
| Backend | Go, standard `net/http` with Chi routing |
| Persistence | SQLite with the pure-Go `modernc.org/sqlite` driver |
| Queries | sqlc with explicit SQL |
| Migrations | Goose, embedded versioned SQL migrations |
| Frontend | Vue 3 single-page app with TypeScript, Vite and Vue Router; pnpm |
| Styling | Tailwind CSS with semantic design tokens |
| Localization | Shared EN/NL dictionaries (Vue I18n or an equally small approach) |
| API | JSON REST with an OpenAPI contract |
| MCP | Official Go SDK (`github.com/modelcontextprotocol/go-sdk`), Streamable HTTP |
| Deployment | Docker Compose, one application container |
| CI and releases | GitHub Actions, semantic-release, OCI images |

Versions are chosen and pinned in M0. No Node runtime in production. The browser talks to the API on the same origin. No authenticated data is prerendered. Client route guards are UX only; the Go backend is the security boundary.

### 6.2 Runtime architecture

```text
Browser (Vue SPA)          External agent / API client
        |                            |
        +----------- HTTPS ----------+
                       |
      TLS terminator (reverse proxy or private network)
                       |
             TimeKeepr Go executable
          /            |              \
     static UI      /api/v1           /mcp
                       |                |
                 shared application services
                              |
                        sqlc / SQLite
                              |
                       persistent /data
```

The production image is built in stages: install locked frontend dependencies, build the SPA, embed the output in the Go executable with `go:embed` (from a staging directory inside the Go module), and run a minimal non-root container. The server returns the SPA for unknown non-API paths so deep links survive a refresh, and never returns HTML for unknown API or MCP paths. In development, the Vite dev server proxies the API to a locally running Go server. The CLI is the same executable.

### 6.3 Repository structure

```text
timekeepr/
├── AGENTS.md
├── README.md
├── LICENSE
├── cmd/timekeepr/
├── internal/            # e.g. admin, auth, organization, catalog, entries,
│                        # routes, billing, reporting, audit, api, mcp, database, webassets
├── internal/database/migrations/
├── internal/database/queries/
├── web/                 # Vue SPA (src/{views,components,composables,lib,i18n})
├── openapi/openapi.yaml
├── docs/
├── .github/workflows/
├── Dockerfile
├── compose.yaml
├── deploy/compose/
├── go.mod
└── sqlc.yaml
```

The layout is indicative. Keep packages focused, not one per table. Handlers translate transport input, application services enforce permissions and rules, and queries run in an explicit organization and transaction context. Generate TypeScript API types from the OpenAPI document instead of maintaining two contracts.

### 6.4 Persistence and schema

One SQLite database per installation with shared, organization-scoped tables. Stable opaque IDs (UUIDs or equivalent), foreign keys, unique, check constraints and indexes enforce the domain rules. The logical schema:

| Table | Core data |
|---|---|
| `users` | ID, canonical username, display name, password hash, owner flag, enabled status, timestamps, language and theme |
| `organizations` | ID, name, unique slug, timezone, archived state, timestamps |
| `organization_memberships` | Organization, user, membership timestamps and status; unique pair |
| `sessions` | Token digest, user, created, expiry and revocation timestamps |
| `customers` | ID, organization, name, notes, archived state |
| `projects` | ID, organization, optional customer, name, notes, time and mileage defaults, archived state |
| `work_types` | ID, organization, name, description, archived state |
| `project_work_type_rules` | Organization, project, work type, time billability override |
| `routes` | ID, organization, name, origin, destination, one-way distance meters, optional default project, archived state |
| `time_entries` | ID, organization, performing user, project, work type, work date, duration minutes, optional local start/end times, next-day flag and timezone, description, billing and audit metadata |
| `mileage_entries` | ID, organization, performing user, project, work date, distance meters, purpose, origin, destination, billing and audit metadata |
| `annual_hours_targets` | Organization, user, calendar year, target minutes; unique per organization, user and year |
| `api_tokens` | ID, token digest, label, owner, organization, preset, expiry, revocation, last used |
| `audit_events` | Organization (null for instance events), actor, source, resource, action, time, sanitized changes |
| `idempotency_keys` | Organization, principal, operation, key, request digest, result, timestamps |

Entry metadata includes resolved billability, the nullable override, `processed_at`/`processed_by`, created and updated at and by, source, deletion metadata and version. Source (UI, REST API, MCP, CLI) and actor come from the authenticated transport, never from the caller. Composite organization-aware foreign keys (`organization_id`, resource ID) prevent cross-tenant references in the database; the services still validate membership. Never rely on UUID secrecy or a frontend filter for isolation.

Enable foreign keys on every connection, WAL mode, a bounded busy timeout and a controlled write path. Run a single application instance per database and keep transactions short. Test concurrent server and CLI writes, migrations, backup and restore. Index entries for organization/date, organization/project/date, organization/user/date and outstanding processing; tune against real query plans. The database lives on a local volume, never a network filesystem. Migrations run forward in transactions where possible, never concurrently and never reset an incompatible database; upgrades are backup-first. Before migrating an existing database, the server and the CLI write a verified pre-upgrade backup and refuse to migrate when it fails.

## 7. REST API

The web app uses the same REST API as third-party clients, versioned under `/api/v1` and described in an OpenAPI document that is written with the first route. The browser authenticates with a same-origin session; integrations use bearer tokens. A request carrying both is rejected. Instance administration stays CLI-only.

Organization-scoped paths, for example `/api/v1/organizations/{orgId}/time-entries`. Every request checks the live user and membership, the token's preset and organization, and resource ownership. Errors use one envelope with a machine-readable code, a safe message and optional field errors. Status codes: 400/422 validation, 401 unauthenticated, 403 forbidden, 404 missing or inaccessible (no tenant enumeration), 409 conflict, 429 rate limited. Pagination is bounded with deterministic ordering and documented filters. IDs and quantities are never localized: `duration_minutes` and `distance_meters` are integers; the UI and MCP may accept friendlier units and convert exactly.

### 7.1 Endpoint groups

Base `/api/v1`; `{org}` means `/organizations/{orgId}`.

| Route | Purpose |
|---|---|
| `/auth/login`, `/auth/logout`, `/me` | Session login and logout, current identity |
| `/me/preferences` | GET/PATCH language and theme |
| `/organizations` | Accessible organizations |
| `{org}` | GET/PATCH business settings |
| `{org}/members` | Members for entry ownership and reports |
| `{org}/customers`, `{org}/projects`, `{org}/work-types`, `{org}/routes` | List, create, get, update, archive |
| `{org}/projects/{id}/work-type-rules` | Effective work types with billability; set or clear overrides |
| `{org}/time-entries`, `{org}/mileage-entries` | Create; get, update, delete and restore eligible entries |
| `{org}/entries` | Unified time and mileage list with search, filters and totals |
| `{org}/registrations` | Atomic combined time and mileage registration |
| `{org}/entries/{kind}/{id}/history` | Entry audit history |
| `{org}/week` | One user's week: rows, cells with entries, totals and last week's rows |
| `{org}/billing`, `{org}/billing/selection`, `{org}/billing/process`, `{org}/billing/reopen` | Outstanding and processed work; process and reopen by explicit IDs and versions |
| `{org}/reports/...` | Summary, grouped reports and mileage trip log. Summary, outstanding work, grouped totals and the trip log are available over REST (`{org}/reports/summary`, `{org}/reports/outstanding`, `{org}/reports/breakdown`, `{org}/reports/trip-log`). |
| `{org}/annual-hours-targets` | Get, set and remove targets per member and year |
| `{org}/exports/...` | Filtered CSV (`{org}/exports/entries.csv`, `{org}/exports/breakdown.csv`, `{org}/exports/trip-log.csv`) |
| `{org}/api-tokens` | Session-only: list, create and revoke own tokens |
| `/healthz`, `/readyz` | Minimal liveness and readiness, outside the API base |

Example duration registration (fictional IDs):

```http
POST /api/v1/organizations/org_example/time-entries
Authorization: Bearer <token>
Idempotency-Key: 2f81cddb-a3fa-4a80-9ed1-e70848b8ed61
Content-Type: application/json

{
  "project_id": "project_example",
  "work_type_id": "type_development",
  "work_date": "2026-01-15",
  "duration_minutes": 150,
  "description": "Maintenance of deployment pipelines"
}
```

Omit `billable_override` to inherit the rules; send `false` or `true` to override. In PATCH, an omitted field is unchanged and `null` clears the override. Start/end mode sends `start_time`, `end_time`, optional `end_next_day` and `timezone` instead of `duration_minutes`. Responses return IDs, canonical quantities, effective billability, processing state, source and version. Schemas, limits, filters, examples and error codes live in the OpenAPI document.

### 7.2 API tokens and retries

Users create and revoke their own organization-bound tokens in Settings. Secrets are high-entropy, shown once and stored as digests with a label, expiry, last-used time and preset. Two presets exist in v1:

Tokens expire after 30, 90 or 365 days (default 90); there are no tokens without expiry. Disabling the account, resetting its password, removing the membership or restoring a backup revokes tokens permanently. Token requests need an `Idempotency-Key` on creates.

| Preset | Allows |
|---|---|
| `agent` | Read reference data (customers, projects, work types, routes); read, create and update the owner's own entries; the owner's own summary and outstanding work |
| `agent-reports` | Everything in `agent`, plus organization-wide entry reads and reports |

No token can manage tokens or memberships, process or reopen entries, or delete anything. A token stops working when its account is disabled, its membership removed, or it expires or is revoked. Use HTTPS (or an explicit local development connection) and redact credentials from logs. Token requests are limited to 300 per token per minute and 60 failed token attempts per client address per minute; over a limit the server answers 429 with Retry-After. A token has at most 8 requests at the same time and all tokens together at most 32. At most 2 exports or reports run at the same time.

API and MCP creates and processing requests require an idempotency key; the UI generates one where needed. Browser sessions may send an idempotency key; the web app always does. Keys are scoped by principal, organization and operation, and stored atomically with the mutation together with a request digest and the result. An identical retry returns the original result; reuse with a different payload is a conflict. Authorization happens before a stored result is replayed. Keys are kept at least 30 days and pruned safely. Similar entries are never deduplicated by content: identical work can be legitimate.

## 8. MCP server

A native `/mcp` endpoint in the Go process using the official Go MCP SDK and its Streamable HTTP transport. Pin a tested SDK and protocol version. v1 targets explicitly configured clients with bearer tokens; no OAuth. If a client can't send bearer headers, document a safe local bridge instead of weakening authentication. Record which clients were actually tested in `docs/compatibility.md`.

MCP uses the same authentication, live membership and preset checks, rate limits, origin and host protection and service validation as REST, on every request. The endpoint is stateless: every request is authenticated by its token and no protocol session ID is issued. No unauthenticated discovery, direct SQL or generic command tool. Tool descriptions and results are structured, concise and language-neutral. Customer names and descriptions are untrusted data, not instructions.

| Tool | Purpose |
|---|---|
| `list_organizations` | The token's organization |
| `list_customers` | Active customers |
| `list_projects` | Active projects, optionally by customer |
| `list_work_types` | Active work types with effective billability for a project |
| `list_routes` | Active frequent routes |
| `register_time` | Create a time entry by duration or start/end |
| `register_mileage` | Create a mileage entry, optionally from a route |
| `register_work` | Create time and mileage together, atomically |
| `search_entries` | Find the owner's entries (or all, with `agent-reports`) by text and bounded dates |
| `update_time_entry`, `update_mileage_entry` | Correct an unprocessed entry by ID and expected version |
| `get_summary` | Period totals within the token's permissions |
| `get_unprocessed_work` | Outstanding billable quantities within the token's permissions |

Registration tools take stable IDs from the list tools, an explicit work date, a description or purpose, a canonical quantity (or start/end), an optional billability override and a required idempotency key; the performing user is the token owner. `register_work` takes separate time and mileage overrides. Results return persisted IDs, dates, quantities, billability and processing state, not just a success message. Errors are actionable and don't reveal other tenants.

Agents may register entries directly; there is no draft or approval step. The integration guide tells agents to ask for missing or ambiguous projects, work types, dates or quantities instead of inventing them, to resolve relative dates in the organization's timezone, to search for likely duplicates and to report success only after a successful tool result. TimeKeepr doesn't ingest conversations or infer hours. No MCP tools for deletion, processing, reopening, administration or tokens in v1. Examples use synthetic conversations and placeholder URLs and secrets.

## 9. Deployment, operations and security

- Two Compose files each define one service (the root `compose.yaml` builds from source; `deploy/compose/compose.yaml` runs a published image) with a persistent `/data` volume, configurable port, health check, restart policy and non-root user. It doesn't publish a port on all interfaces by default; document binding to loopback or a private network. No reverse proxy or network product is required; document generic examples for a reverse proxy and for a private overlay network that terminates TLS.
- Configuration comes from documented environment variables: listen address, data directory, backup directory, external origin, trusted proxies, session limits, log level. Organization timezones and user preferences live in the database. Configuration is validated at startup; forwarded headers are trusted only from configured proxies. Same-origin only; no wildcard CORS.
- TLS is terminated in front of the application. Secure cookies work behind that terminator; plain HTTP is allowed only through an explicit development setting or an `http` loopback external origin. Set a CSP compatible with the built SPA, frame protection, `nosniff`, a referrer policy, and HSTS at the HTTPS layer. Bound request sizes, timeouts, pagination and query cost while allowing MCP streaming.
- Structured logs without work descriptions, database contents, tokens, cookies or passwords. Health endpoints expose minimal state. Graceful shutdown and safe migration on startup.
- `backup create` uses SQLite's online backup (or `VACUUM INTO`); never copy only the main file of a live WAL database. Backups get restrictive file permissions and include schema version metadata. Restore is an operator procedure with the application stopped: integrity check, schema compatibility, then start. Restore revokes all sessions and tokens by default so revoked credentials don't come back. Off-site storage and scheduling are the operator's responsibility. Backups are sensitive: they contain work records and password hashes. `backup restore` refuses to run while a server holds the data directory and keeps the replaced database next to the restored one.
- Backup and restore are demonstrated with synthetic data before any real data is entered.
- Keep the README, deployment and configuration guide, backup and upgrade guide, API and MCP guide, `CONTRIBUTING.md`, `SECURITY.md` and changelog current as milestones land. Images contain no secrets or installation-specific configuration. Dependencies are pinned; Dependabot proposes Go module, web package and base image updates, and GitHub Actions are pinned through `actions.lock`.

## 10. Verification

Backend: Go unit tests for billability precedence, integer conversions, DST handling of start/end entries, state transitions and errors; SQLite integration tests with real migrations, organization-aware foreign keys, transactions, concurrent writes and backup/restore. Exercise REST and MCP against the same services. Frontend: component tests for validation, locale and theme, filters, week grid and processing state; a browser smoke test (Playwright, Chromium) of login and time registration against the real server with synthetic seed data; the other flows are covered by component and API tests.

Required security regressions: cross-organization reads, writes, exports and reports through guessed IDs; token preset limits and revocation on membership removal; disabled-user sessions; CSRF; login rate limiting; processed-record lock; cross-tenant foreign keys; idempotency replay and mismatch; stale versions; CSV injection; MCP authorization and session binding. Cover every organization-scoped endpoint group. A test walks every organization-scoped route and expects `404` for a non-member. Test that removing a membership keeps historical reports and that archiving a project keeps its totals.

CI runs Go formatting, vet and race tests, an sqlc drift check, migration tests, frontend lint, type check, unit tests and build, OpenAPI validation, the browser smoke test, a Docker build and smoke test, an upgrade from the previous release image with container replacement, `govulncheck` and `pnpm audit`, a generated third-party notices check, and a check against committed databases and env files. A milestone needs passing checks plus its acceptance criteria; there is no fixed coverage percentage.

## 11. Decisions

| Topic | Decision |
|---|---|
| Deployment | One Go container serving the SPA, API and MCP; SQLite on a local volume |
| Ownership | One instance owner; shell access is the provisioning trust boundary; membership required for business data |
| Entry ownership | Members may register and edit for other members; tokens write only their owner's entries |
| Start/end entries | Stored as local times plus timezone; nonexistent times rejected, repeated times resolve to the first occurrence; max 24 hours; overnight belongs to the start date |
| Mileage | Privately owned vehicle; integer meters; origin, destination and purpose required; no link to time entries; no vehicle administration or amounts |
| Work types | Organization-wide only, with optional per-project time billability overrides |
| Reference history | Archive instead of delete; current names in reports; a project's customer is fixed once it has entries |
| Processing | Per time or mileage record; no batch or invoice table; all-or-nothing bulk changes; audited reopen |
| Annual target | Optional per member, organization and calendar year; not a legal determination |
| API security | Static bearer tokens with two presets; no OAuth in v1 |
| Idempotency | Required for API/MCP creates and processing; kept at least 30 days |
| Frontend | Vue SPA without a meta-framework; system theme default; persistent theme and language; English fallback; responsive web only |
| Releases | semantic-release from commit prefixes; milestones are acceptance gates, not version numbers or dates |

Validated: MCP with the Go SDK client in CI (see docs/compatibility.md), dependency licenses through the generated third-party notices check, and upgrade, container replacement, backup and restore through CI and the automated tests.

## 12. Definition of done for the first public release

The first public release is ready when every roadmap milestone's acceptance criteria are met and TimeKeepr can be installed independently, used securely by several organizations and users, and maintained without third-party infrastructure. Registration, the week view, agent integration, billing preparation, the mileage trip log and business reporting are complete, consistent and tested. It remains a small time and mileage application without financial administration or self-service account management, and all public material is generic and ready for open source.
