# TimeKeepr

TimeKeepr is a small, self-hosted application for registering business time and mileage, preparing billing summaries and reporting business activity. It is a Go executable that serves a Vue single-page app, a JSON REST API and an MCP endpoint, backed by one SQLite database.

This file is the guide for anyone changing the code, human or agent. The product rules live in [docs/SPEC.md](docs/SPEC.md) and the milestone plan in [docs/ROADMAP.md](docs/ROADMAP.md). Read both before starting a milestone.

## Public repository

The repository is public. Everything in it must be safe to publish.

- Use synthetic data only: fictional organizations, people, customers, addresses and descriptions in code, fixtures, tests, screenshots, examples and docs. Use `example.com`/`example.org` domains and placeholder secrets such as `<token>`.
- Never commit databases, backups, `.env` files, tokens, password hashes, private hostnames or details of a specific installation.
- Keep code, defaults and docs generic. Named clients, proxies or network tools appear only in compatibility notes and example configurations, never as requirements.
- No runtime telemetry, analytics, external asset fetches or mandatory cloud services. The default installation needs no email, external identity provider, separate database server or paid service.
- The project is MIT-licensed. Check the license and provenance of each new dependency and keep required third-party notices.

## Scope

- [docs/SPEC.md](docs/SPEC.md) is binding for functional rules and its explicit exclusions (section 2.1). Endpoint names and internal layouts are guidance until published in the OpenAPI contract.
- Build milestones in order, each as its own pull request that leaves a runnable application. Don't build features from later milestones unless the current one needs the foundation.
- A change to scope or a business rule updates SPEC.md in the same pull request and needs maintainer approval. Never relax an acceptance criterion silently.
- Keep the [roadmap](docs/ROADMAP.md) status column current when a milestone is planned or delivered.

## Architecture rules

- Business rules live in the Go application services. The REST API, MCP tools and CLI call the same services and the same authorization checks; the browser only previews.
- Every organization-scoped query runs with an explicit organization ID and checks live membership. Never rely on ID secrecy or frontend filtering for tenant isolation.
- Quantities are integers: minutes for time, meters for distance. Convert human input exactly and reject excess precision instead of rounding.
- Prefer simple, idiomatic Go and Vue. No microservices, generic frameworks or abstractions for problems that don't exist yet. Don't expose sqlc structs as public API types.
- Instance administration is CLI-only. Never add provisioning routes to HTTP or MCP.

## Design and frontend

- Design and review UI work with [Impeccable](https://impeccable.style/). Record any justified exception to its findings in the pull request.
- Every screen works in light and dark themes, in English and Dutch, at desktop and mobile widths. Use the shared semantic tokens and translation dictionaries. Status never depends on color alone.
- Target WCAG 2.2 AA: keyboard navigation, visible focus, labels for screen readers, reduced motion.

## Development

Go 1.27.5, Node 26 and pnpm 12.28.0 (pinned in `web/package.json`; pnpm install policy in `web/pnpm-workspace.yaml`). Run these before every pull request:

- Go: `go test -race ./...`, `go vet ./...`, `gofmt -l cmd internal` (no output) and `go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 diff` (sqlc output is up to date).
- Web: `pnpm --dir web run lint` (ESLint, Redocly on `openapi/openapi.yaml`, generated API types up to date), `pnpm --dir web run type-check`, `pnpm --dir web run test` and `pnpm --dir web run build`.
- Notices: run `make notices` after any dependency change and `make notices-check` before every pull request. A Dependabot pull request whose license texts changed needs `make notices` on its branch.
- Browser smoke test: `make build`, `pnpm --dir web exec playwright install chromium`, then `pnpm --dir web run test:e2e`.
- Development server: `pnpm --dir web dev` runs Vite and the Go server together (`web/scripts/dev.mjs`).
- The container image builds with `docker build .`; CI also smoke-tests it.
- Makefile targets: `make fmt`, `make vet`, `make test`, `make generate` (sqlc and API types), `make web` (build and embed the SPA), `make build`, `make image` and `make dev`.
- Write a failing test first for a bug fix. Authentication, tenant isolation, billability, processing, time and distance calculations and transactions need regression tests.
- Report the checks you ran and their results. Say what you did not test.

## Logging and security

- Never log passwords, tokens, cookies, session secrets, work descriptions or database contents. Redact `Authorization` and `Cookie` headers.
- Permission checks fail closed. Update `docs/security.md` when authentication, authorization, tokens or limits change.
- Report vulnerabilities as described in `SECURITY.md`, not in public issues.

## Commits and releases

Releases are cut by semantic-release from the commit messages on `main`. Prefix every commit and pull request title:

- `feat:` new functionality (minor release)
- `fix:` a corrected defect (patch release)
- `chore:` maintenance, docs, dependencies (patch release)
- `breaking:` an incompatible change for users, API clients or operators (major release); describe the required action in the commit body.

Pull request descriptions have `## Summary`, `## Before merge` and `## After merge` sections (`None.` where empty). Commit lockfiles with dependency changes.
