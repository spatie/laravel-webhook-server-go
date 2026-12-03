---
title: Introduction
weight: 1
---

This package sends webhooks from your Laravel Go application. It signs requests, retries failed deliveries through Laravel's queue, and fires events so you can track each attempt.

```go
func sendWebhook(ctx context.Context) (queue.JobID, error) {
    return webhookserver.From(ctx).
        Call("https://other-app.com/webhooks").
        Payload(map[string]any{"event": "order.created", "order_id": 123}).
        Secret("your-shared-secret").
        Dispatch(ctx)
}
```

The receiving application gets a JSON POST request, a `Signature` header containing an HMAC-SHA256 signature, and a stable `Webhook-Id` header. Only a final `2xx` response succeeds. Failed deliveries are retried twice by default, after 10 and 100 seconds.

## Included in the Go port

- Laravel's HTTP client sends requests, so application tests can use `httpclienttest`.
- JSON and raw bodies are signed using the exact bytes sent, unchanged across retries.
- Stable delivery IDs help receivers deduplicate requests.
- Optional response-aware retries support selected status codes, `Retry-After` and full jitter.
- Queued event listeners receive buffered HTTP responses, including binary bodies.

Requires Go 1.27 and Laravel Go `v0.1.0`. Start with [installation and setup](installation-and-setup.md), or read [differences from PHP](upgrading.md).

If you need to receive webhooks, take a look at [laravel-webhook-client-go](https://github.com/spatie/laravel-webhook-client-go). It is not a dependency of this package.
