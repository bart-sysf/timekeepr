# TimeKeepr

A small, self-hosted application for registering business time and mileage, preparing billing summaries and reporting business activity. It replaces a spreadsheet; it is not an accounting or workforce management system.

TimeKeepr is under construction. The current build lets an operator create users, organizations and memberships on the command line; members log in and switch between their organizations in a themed, bilingual shell (English and Dutch, light and dark). Members manage customers, projects, work types and routes, and register, search, edit and export time and mileage. External agents do the same through the REST API or MCP with an API token; see the [agent integration guide](docs/integration.md). The operator can back up and restore the instance and delete an archived organization. There is no billing or reporting screen yet. See the [specification](docs/SPEC.md) and the [roadmap](docs/ROADMAP.md).

## Quick start

To try TimeKeepr out, build it from source with the `compose.yaml` in this repository. To run a release on a server, follow the [deployment guide](docs/deployment.md) instead.

You need Docker with Compose.

```sh
docker compose up -d --build
```

Then create the owner, an organization and its first member (see [docs/administration.md](docs/administration.md) for every command). `--password-stdin` reads the password from the first line of standard input; without it the command asks twice on a terminal.

```sh
docker compose exec timekeepr /timekeepr admin init --username owner --display-name "Olivia Owner"
printf '%s\n' "$PASSWORD" | docker compose exec -T timekeepr /timekeepr user create --username alice --display-name "Alice Example" --password-stdin
docker compose exec timekeepr /timekeepr org create --name "Example Company" --slug example --timezone Europe/Amsterdam
docker compose exec timekeepr /timekeepr org add-user example alice
```

Open <http://127.0.0.1:8080> and log in. The port is bound to the loopback interface only; put a reverse proxy with TLS in front of it to reach TimeKeepr from other machines. The database lives in the `timekeepr-data` volume, mounted at `/data`; backups go to the `timekeepr-backups` volume at `/backups`.

The container reports health through `timekeepr healthcheck`. Probe it yourself with `GET /healthz` (the process serves HTTP) and `GET /readyz` (the database answers).

For a server, `deploy/compose/compose.yaml` runs a published release: see [docs/deployment.md](docs/deployment.md), and [docs/upgrade.md](docs/upgrade.md) for new versions. Images are published for linux/amd64 only.

## Configuration

`timekeepr serve` reads its configuration only from environment variables. An invalid value, or any other variable starting with `TIMEKEEPR_`, stops the server at startup with a message naming the variable.

| Variable | Default | Meaning |
|---|---|---|
| `TIMEKEEPR_LISTEN` | `:8080` | Address to listen on, as `host:port` or `:port`. |
| `TIMEKEEPR_DATA_DIR` | `/data` | Directory for the SQLite database and the instance lock. Created with mode 0700. |
| `TIMEKEEPR_BACKUP_DIR` | the data directory | Where the automatic pre-upgrade backup is written. The image sets `/backups`. |
| `TIMEKEEPR_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `TIMEKEEPR_LOG_FORMAT` | `json` | `json` or `text`. Logs go to stderr. |
| `TIMEKEEPR_DEV` | `false` | `true` or `false`. Local development only: lets the server start without an external origin. |
| `TIMEKEEPR_EXTERNAL_ORIGIN` | none | Required unless `TIMEKEEPR_DEV=true`. The address people type in the browser: `https://host[:port]`, or `http://` with host `localhost`, `127.0.0.1` or `[::1]`. No path, query or userinfo. The root `compose.yaml` defaults it to `http://127.0.0.1:8080`; `deploy/compose/compose.yaml` requires it. |
| `TIMEKEEPR_TRUSTED_PROXIES` | empty | Comma-separated IP addresses or CIDR ranges of reverse proxies whose `X-Forwarded-For` header is trusted for login rate limiting. |
| `TIMEKEEPR_SESSION_MAX_AGE` | `720h` | Absolute session lifetime, a Go duration from `1h` to `8760h`. |
| `TIMEKEEPR_SESSION_IDLE_TIMEOUT` | `168h` | A session unused for this long ends. A Go duration from `5m` up to the maximum age. |

The administration commands read the same variables (they need only `TIMEKEEPR_DATA_DIR`, plus `TIMEKEEPR_BACKUP_DIR` for a pre-upgrade backup, and an invalid variable still stops them). Only one server may use a data directory at a time; the CLI may run next to it. Back up with `timekeepr backup create`, which works while the server runs; see [backup, restore and organization deletion](docs/backup.md).

## API tokens

Scripts and agents use the REST API as a member, with `Authorization: Bearer <token>`. Create a token under **Settings › API tokens** in the organization; it works only there, expires after at most a year and can be revoked at any time. [Security](docs/security.md#api-tokens) lists what each access level may do.

## Development

You need Go 1.27.5, Node 26 and pnpm 12.28.0 (see [AGENTS.md](AGENTS.md) for every check).

```sh
pnpm --dir web install
pnpm --dir web dev      # Vite on :5175 and the Go server on :6175, together
make test               # Go tests with the race detector
make build              # build the web app, embed it, build bin/timekeepr
```

[CONTRIBUTING.md](CONTRIBUTING.md) lists the checks to run before a pull request.

## Releases

Every merge to `main` runs the checks, builds the image and, after the merge of an approved pull request, cuts a semantic release from the commit prefixes: `breaking:` is a major release, `feat:` a minor one, and `fix:` and `chore:` are patch releases. The image is published as `ghcr.io/bart-sysf/timekeepr:<version>`; a published tag is never overwritten.

## License

[MIT](LICENSE). The licenses of the software that ships with TimeKeepr are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
