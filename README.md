# TimeKeepr

A small, self-hosted application for registering business time and mileage, preparing billing summaries and reporting business activity. It replaces a spreadsheet; it is not an accounting or workforce management system.

TimeKeepr is under construction. The current build serves an empty, themed, bilingual shell (English and Dutch, light and dark) and reports its health. See the [specification](docs/SPEC.md) and the [roadmap](docs/ROADMAP.md).

## Quick start

You need Docker with Compose.

```sh
docker compose up -d --build
```

Open <http://127.0.0.1:8080>. The port is bound to the loopback interface only; put a reverse proxy with TLS in front of it to reach TimeKeepr from other machines. The database lives in the `timekeepr-data` volume, mounted at `/data`.

The container reports health through `timekeepr healthcheck`. Probe it yourself with `GET /healthz` (the process serves HTTP) and `GET /readyz` (the database answers). To run a published release instead of building from source, set the `image` in `compose.yaml` to `ghcr.io/bart-sysf/timekeepr:<version>` and remove the `build` line. Images are published for linux/amd64 only.

## Configuration

`timekeepr serve` reads its configuration only from environment variables. An invalid value, or any other variable starting with `TIMEKEEPR_`, stops the server at startup with a message naming the variable.

| Variable | Default | Meaning |
|---|---|---|
| `TIMEKEEPR_LISTEN` | `:8080` | Address to listen on, as `host:port` or `:port`. |
| `TIMEKEEPR_DATA_DIR` | `/data` | Directory for the SQLite database and the instance lock. Created with mode 0700. |
| `TIMEKEEPR_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `TIMEKEEPR_LOG_FORMAT` | `json` | `json` or `text`. Logs go to stderr. |
| `TIMEKEEPR_DEV` | `false` | `true` or `false`. Local development only. |

Only one server may use a data directory at a time. Back up the data directory (or the volume) while the server is stopped.

## Development

You need Go 1.27.4, Node 26 and pnpm 12.28.0 (see [AGENTS.md](AGENTS.md) for every check).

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

[MIT](LICENSE)
