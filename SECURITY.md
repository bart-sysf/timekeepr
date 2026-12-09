# Security policy

## Supported versions

Only the latest release receives security fixes.

## Reporting a vulnerability

Report vulnerabilities privately through GitHub's **Report a vulnerability** button on the repository's **Security** tab. Please don't open a public issue.

Include:

- the server version (`timekeepr version`);
- the relevant configuration, without tokens, keys or other secrets;
- the steps to reproduce;
- the impact you expect.

Reports are handled on a best-effort basis. Fixes ship as a new release, and the advisory credits you if you want.

## Deployment notes

The published compose file binds TimeKeepr to `127.0.0.1` only, runs a read-only container as a non-root user with all capabilities dropped, and keeps data in a named volume. Put a reverse proxy with TLS in front of it before exposing it to a network. The threat model and a deployment checklist will be added as authentication arrives.
