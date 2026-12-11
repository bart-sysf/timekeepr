# Contributing

Thanks for helping improve TimeKeepr.

## Scope

[docs/SPEC.md](docs/SPEC.md) holds the product rules and [docs/ROADMAP.md](docs/ROADMAP.md) the milestone plan; [AGENTS.md](AGENTS.md) holds the working rules for code, design and tests. Keep code, defaults, docs and examples generic: fictional data only, no real names, hostnames or secrets.

## Prerequisites

Go 1.27.5 (see `go.mod`), Node 26 and pnpm 12.28.0 (see `web/package.json`).

## Checks

Before opening a pull request, run:

```sh
go test -race ./...
go vet ./...
gofmt -l cmd internal        # no output
go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 diff
pnpm --dir web run lint
pnpm --dir web run type-check
pnpm --dir web run test
pnpm --dir web run build
make notices-check
```

The browser smoke test needs the built binary and, once, Playwright's Chromium:

```sh
make build
pnpm --dir web exec playwright install chromium
pnpm --dir web run test:e2e
```

Run `make notices` after any dependency change and commit `THIRD_PARTY_NOTICES.md`. A Dependabot pull request whose license texts changed fails the notices check until someone runs `make notices` on its branch. A new Go module also needs its reviewed license in `notices.json`.

The `make fmt`, `make vet`, `make test` and `make generate` targets cover the Go side and code generation. CI runs the same checks, plus `govulncheck`, `pnpm audit` and the browser smoke test, builds and smoke-tests the container image, and upgrades the previous release to it. Run `make generate` after changing a migration, a query or `openapi/openapi.yaml`, and commit the result.

## Commits and pull requests

- Commit messages and pull request titles start with `feat:`, `fix:`, `chore:` or `breaking:`. They drive the releases (see [Releases](README.md#releases)); describe the required update in the body of a `breaking:` commit.
- Add or update tests for every behavior change, and write the failing test first for a bug fix.
- A new configuration variable goes in the README configuration table in the same change.
- Update the docs that describe what you changed.

## Repository settings

The maintainer keeps these GitHub settings. Change them only on purpose, and update this list when you do.

- Ruleset "main" on the default branch: "Restrict deletions" and "Block force pushes". Required checks and required pull requests are left out, because semantic-release pushes the release commit to `main`. A failing check still stops a release: the `authorize` job needs every check job.
- Ruleset "release tags" on `refs/tags/v*`: "Restrict deletions", "Block force pushes" and "Restrict updates", so a published version never moves. semantic-release can still create new tags.
- Pull requests merge with a merge commit only (squash and rebase are off), so semantic-release sees every prefixed commit. Merged branches are deleted.
- Code security: Dependabot alerts and security updates, secret scanning with push protection, private vulnerability reporting, and CodeQL default setup for Actions, Go and JavaScript/TypeScript.
- The `ghcr.io/bart-sysf/timekeepr` package is public, so pulling a release needs no GitHub login.

## Security issues

Don't open a public issue for a vulnerability. Follow [SECURITY.md](SECURITY.md).
