# Changelog

## v0.1.1 - 2026-12-03

- Allow adding per-call headers after clearing the default headers without a nil-map panic.

## v0.1.0 - 2026-12-02

Initial Go port of Spatie's Laravel Webhook Server for Laravel Go v0.1.0.

- Send signed JSON, raw binary and explicit GET-query webhooks through Laravel's HTTP client.
- Dispatch native queue jobs with stable delivery IDs, delayed retries, status policies, Retry-After and jitter.
- Replace jobs, signers, serialization, backoff, retry termination and HTTP transport behavior.
- Receive native events with serializable response snapshots, including in queued listeners.
- Configure proxies, TLS verification, custom CA bundles and mutual TLS.

See the documentation for differences from PHP, including JSON encoding, encrypted key loading and Horizon integration.
