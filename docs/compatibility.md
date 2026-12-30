# Compatibility

## MCP

Tested with the TimeKeepr release that introduced MCP (see [the releases](https://github.com/bart-sysf/timekeepr/releases)).

- Server library: `github.com/modelcontextprotocol/go-sdk v1.9.1`, stateless Streamable HTTP.
- Protocol versions supported by that SDK: `2026-07-28` (latest), `2025-11-25`, `2025-06-18`, `2025-03-26` and `2024-11-05`.
- The server takes one message per request. It refuses a list of messages, which only revision `2025-03-26` allowed.

### Tested clients

- Go SDK client v1.9.1, automated (`internal/mcpserver` tests over HTTP).

### Untested clients

Other MCP clients that support Streamable HTTP with custom headers should work; report results.

How to connect is in [integration.md](integration.md).
