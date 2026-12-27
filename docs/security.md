# Security

How TimeKeepr authenticates people and what protects each request. Report vulnerabilities as described in [SECURITY.md](../SECURITY.md).

## Passwords

Passwords are hashed with argon2id (`golang.org/x/crypto/argon2`) and a random 16-byte salt, producing a 32-byte key. The parameters are time 3, memory 64 MiB and 4 threads (the second recommended option of RFC 9106). The hash is stored in PHC form, `$argon2id$v=19$m=65536,t=3,p=4$<salt>$<hash>`, so parameters can change later without breaking old hashes. Verification reads the parameters from the stored string, refuses out-of-range values (memory above 1 GiB, time above 10, threads above 16) and compares in constant time.

At most two hashes are computed at the same time across the process, which bounds the peak at about 128 MiB. The container limit is 512 MiB with `GOMEMLIMIT` at 460 MiB. A login waiting for a free slot gives up when the client disconnects.

Benchmark the cost on your own hardware before changing anything:

```sh
go test -run '^$' -bench BenchmarkHashPassword ./internal/auth
```

A login should take a fraction of a second. The parameters are constants in `internal/auth/password.go`; raise them only if the benchmark leaves room and memory allows it.

A password is at least 12 characters and at most 256 bytes. Passwords and hashes are never logged or audited. Unknown users, wrong passwords, disabled users and users without a password all produce the same answer, each after verifying one hash, so neither the response nor its timing shows which accounts exist. A name that cannot be a username is refused with the same answer without a hash, which says nothing about accounts.

## Sessions

A login creates a 32-byte random token and sends it in the cookie `timekeepr_session`. Only the SHA-256 digest of the token is stored. A login always issues a new token and revokes the session it was sent with. A session is valid while it is not revoked, its absolute lifetime (`TIMEKEEPR_SESSION_MAX_AGE`, default 30 days) has not passed, it was used within `TIMEKEEPR_SESSION_IDLE_TIMEOUT` (default 7 days) and the user is enabled. The last-used time is written at most once an hour. A login removes sessions that expired or were revoked more than 30 days ago.

Sessions belong to a user, not to an organization. Organization access is checked against the live membership on every request, so removing a membership takes effect on the next request without ending the user's other work. Disabling a user and setting a new password revoke all of the user's sessions.

## Cookies

The cookie is `HttpOnly`, `SameSite=Lax` and has `Path=/`. It has the `Secure` flag exactly when `TIMEKEEPR_EXTERNAL_ORIGIN` is an `https` address. An `http` loopback origin (`localhost`, `127.0.0.1` or `[::1]`) sends the cookie without `Secure`, which works in every browser, including Safari, and is acceptable because the traffic never leaves the host. Any other deployment must use `https`; the configuration refuses other `http` origins.

## Cross-site requests

Requests that change data (POST, PUT, PATCH, DELETE under `/api/v1`) pass three checks:

1. Go's `http.CrossOriginProtection` rejects browser requests marked cross-site by `Sec-Fetch-Site`, or whose `Origin` differs from the `Host`. The configured external origin is added as a trusted origin.
2. When an `Origin` header is present and an external origin is configured, it must equal that origin exactly.
3. A request with a body must be `application/json`.

Bodies are limited to 64 KiB, except `billing/process` and `billing/reopen`, which accept 128 KiB so that a batch of 1,000 entries fits. Unknown JSON fields are rejected. There is no synchronizer token: fetch metadata, `SameSite=Lax` and JSON-only writes cover the browser cases. No CORS headers are sent. Requests with an API token pass the same checks; a client that sends no `Origin` or fetch metadata is not a browser and passes the first two.

## API tokens

Members create their own tokens in the organization's Settings, for tools that use the REST API or the [MCP endpoint](integration.md) as them. A token is `tkr_` followed by 32 random bytes in unpadded base64url (47 characters). It is shown once, in the answer to the create request. Only the SHA-256 digest of the whole string is stored, with the first 8 characters as a hint. A token is never logged, audited or returned again.

A client sends `Authorization: Bearer <token>`. A request that also carries the session cookie is refused with `400`. Login and logout refuse an `Authorization` header with `403`, and `GET /meta` ignores it.

A token expires after 30, 90 or 365 days and works in one organization only: any other organization answers `404`, as for a non-member. Every request checks that the token is not revoked or expired, that the account is enabled and that the membership is active. These all answer the same `401`. An archived organization stays readable and refuses writes.

The owner can revoke a token at any time. `user disable` and `user set-password` revoke all of a user's tokens, `org remove-user` revokes the user's tokens of that organization, and `backup restore` revokes every token. Revocation is permanent: enabling the user or adding the membership again does not bring a token back. A member holds at most 20 active tokens per organization.

| A token may | `agent` | `agent-reports` |
|---|---|---|
| Read the organization, customers, projects, work types, work type rules and routes | yes | yes |
| List members | no | yes |
| Read entries, their history, the week, the exports, the summary, the breakdown, the trip log, outstanding work, billing totals and annual targets | its owner's | everyone's |
| Create and correct entries | its owner's | its owner's |
| Set or remove annual targets (`annual-hours-targets`) | no | no |

No token can delete, restore, process or reopen entries, read a billing selection, change the catalog or the organization, manage tokens or preferences, or log in. A route added later is refused to tokens unless it states otherwise. Creates need an `Idempotency-Key`, scoped to the token.

Entries and audit events written with a token have the source `api` through REST and `mcp` through MCP, and the audit events carry the token's ID. Requests with a token are rate limited; see Token rate limits. Use HTTPS, and treat a token like a password.

## MCP

`/mcp` accepts API tokens only. Each request, `initialize` and `tools/list` included, is checked like a REST token request: the token is not revoked or expired, the account is enabled and the membership is active. Each tool call reads the membership again and applies the token's preset. There is no unauthenticated discovery, and a session cookie never authenticates. A request that carries both a cookie and a token is refused.

The endpoint is stateless. It issues no session ID and keeps nothing between requests. It takes one message per request: a list of messages is refused with `400` for every protocol version.

Before the token is looked at, the `Host` header must name the host of `TIMEKEEPR_EXTERNAL_ORIGIN`, or `localhost`, `127.0.0.1` or `[::1]` when none is set. This replaces the SDK's localhost protection against DNS rebinding and still works behind a proxy on the same host that passes the public name on. The REST cross-origin checks apply as well. Bodies are limited to 64 KiB.

Writes through MCP have the source `mcp` in entries and audit events, with the token's ID. Tool arguments, descriptions and tokens are never logged; the request log holds the method, path, status and duration. A failed token check answers a plain-text `401`, and an unexpected error never returns its cause.

## Login rate limits

Limits are kept in memory in fixed 15-minute windows:

- 20 login attempts per client address;
- 5 failed attempts per username and client address together;
- 100 failed attempts per username from all addresses together.

The two username limits hold whether or not the user exists. An attempt counts before the password is checked. So attempts made at the same time cannot pass a limit, and a refused attempt does not count against a username. A successful login clears the failures of that username and address, and takes its own attempt out of the count per username. Over a limit the server answers `429` with a `Retry-After` header before it computes any hash.

Someone who shares your address, or who uses 20 addresses, can still block your name for up to 15 minutes. Open sessions and API tokens keep working. A name that cannot be a username counts for the address only.

The limits restart empty when the server restarts, which is acceptable for a single instance.

## Token rate limits

Requests with an API token, over REST and MCP together, are limited to 300 per token per minute, and rejected tokens to 60 per client address per minute. The counts are kept in memory in fixed one-minute windows and restart empty with the server. Only a bearer token that was presented and rejected counts as a failure; a missing or malformed `Authorization` header does not. A blocked address is refused before its token is checked, so a valid token from that address is refused too until the window ends. Over a limit the server answers `429` with a `Retry-After` header. Session requests are not affected.

A token also has at most 8 requests at the same time, over REST and MCP together, and all tokens together have at most 32. One more answers `429` with `Retry-After: 1`. A place is free again as soon as a request ends.

## Exports and reports

At most 2 large reads run at the same time, over REST and MCP together, and tokens together use at most one of these two places. Large reads are the three CSV exports, the summary, the outstanding work, the breakdown, the trip log, the billing totals and the billing selection. One more waits for a place for at most 10 seconds. After that REST answers `429` with the code `rate_limited` and `Retry-After: 10`, and MCP answers a tool error with the same code.

`TIMEKEEPR_TRUSTED_PROXIES` decides the client address (see [Trusted proxies](#trusted-proxies)). Behind a proxy that is not listed, all clients share the proxy's address, so one client sending bad tokens blocks the others for up to a minute.

## Trusted proxies

The client address is the TCP peer. Behind a reverse proxy every request would appear to come from the proxy, so list its address in `TIMEKEEPR_TRUSTED_PROXIES` (IP addresses or CIDR ranges). For a request from a listed proxy, the client is the rightmost `X-Forwarded-For` entry that is not itself a listed proxy, or the leftmost entry when all of them are. Without the setting, forwarded headers are ignored, and with an `https` external origin the server logs a warning at the start. Make sure the proxy overwrites or appends to `X-Forwarded-For` instead of passing a client-supplied value through unchanged.

In the [deployment layout](deployment.md), a proxy on the same host reaches TimeKeepr from the compose network's gateway, so `.env.example` trusts that network, `172.16.240.0/24`. This is safe only while `TIMEKEEPR_BIND` is a loopback address. With any other bind, clear `TIMEKEEPR_TRUSTED_PROXIES` or list the proxy's own address.

The login and rejected-token limits count a public IPv6 address by its /64 network. IPv4 addresses, private IPv6 addresses (`fc00::/7`) and link-local addresses count one by one.

## Registration data

Every member of an organization may read and write its time and mileage entries, including entries of other members. Each request checks the live membership, and the database ties an entry to a project, work type and member of the same organization. Processed entries cannot be changed until a member reopens them. Processing and reopening need a session and an `Idempotency-Key`, change at most 1,000 entries, all or none, and are audited per entry.

An `Idempotency-Key` is scoped to the organization, the user (or the API token) and the operation, and kept for 30 days with a digest of the request and the response. Membership and the organization's archived state are checked before a stored response is replayed.

The CSV export is limited to 50,000 entries. Text cells that a spreadsheet could read as a formula start with an apostrophe.

## Audit

Security and administration events go to the append-only `audit_events` table in the same transaction as the change: logins (including failures, with a reason), logouts, every command-line change, every API token created or revoked, and every change to catalog records and entries. Database triggers reject updates and deletes; only `org delete` removes events, those of the organization it deletes. No row holds a password, hash, token or token digest. This protects against application bugs, not against someone with write access to the database file.

## Backups

A backup holds the whole database: work records of every organization, password hashes, session digests and API token digests. `backup create` creates the file with mode `0600` before writing to it, but does not encrypt it; protect copies as you protect the data directory. The same applies to the database that `backup restore` keeps aside.

Restoring revokes every session and API token, so one revoked after the backup does not return. Other access changes made after the backup (passwords, disabled users, removed memberships) are undone and must be repeated. See [backup.md](backup.md).
