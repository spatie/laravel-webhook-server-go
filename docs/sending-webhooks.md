---
title: Sending webhooks
weight: 3
---

## Send a JSON payload

```go
func sendWebhook(ctx context.Context) (queue.JobID, error) {
    return webhookserver.From(ctx).Call("https://other-app.com/webhooks").
        Payload(map[string]any{"key": "value"}).
        Secret("your-shared-secret").Dispatch(ctx)
}
```

Import `webhookserver "github.com/spatie/laravel-webhook-server-go"`. In a handler, pass `r` as the context. In a job, listener or command, pass its `ctx`. Always handle the returned error.

The payload is JSON-encoded once before dispatch. The package signs and sends those exact bytes on every attempt. Invalid JSON payloads return an error at dispatch, including when signing is disabled.

## Send synchronously or conditionally

Use `DispatchSync(ctx)` to make the request immediately instead of putting it on the queue. Synchronous calls do not wait or loop through retries.

The methods `DispatchIf(ctx, condition)`, `DispatchUnless(ctx, condition)`, `DispatchSyncIf(ctx, condition)` and `DispatchSyncUnless(ctx, condition)` conditionally send a webhook.

## Change the HTTP verb and headers

The default verb is `POST`. Override it with `Configure` and add headers with `Header`:

```go
func sendUpdate(ctx context.Context) (queue.JobID, error) {
    return webhookserver.From(ctx).Call("https://other-app.com/webhooks").
        Payload(map[string]string{"key": "value"}).Secret("your-shared-secret").
        Configure(func(o *webhookserver.Options) { o.Method = "PUT" }).
        Header("X-Source", "billing").Dispatch(ctx)
}
```

Add default headers through `cfg.Headers`, or use `Header` for a single call. Laravel HTTP global hooks and default headers apply. Explicit webhook headers override matching global headers. Middleware that changes a signed body must also update its signature.

For GET requests, pass query parameters as `net/url.Values`:

```go
func sendQuery(ctx context.Context) error {
    return webhookserver.From(ctx).Call("https://other-app.com/webhooks").
        Query(url.Values{"order_id": {"123"}}).
        Payload(map[string]int{"order_id": 123}).
        Secret("your-shared-secret").DispatchSync(ctx)
}
```

GET requests send query parameters and sign the JSON representation of `Payload`, not an empty body. `Query` uses its string-slice values as the payload by default. Call `Payload` afterwards when the receiver expects another representation. Raw GET calls are not supported.

## Send a raw body

Use `RawBody` instead of `Payload` to send XML, pre-encoded JSON, or arbitrary binary bytes. Set a matching Content-Type:

```go
func sendXML(ctx context.Context) error {
    return webhookserver.From(ctx).Call("https://other-app.com/webhooks").
        RawBody([]byte("<root>someXMLContent</root>")).
        Header("Content-Type", "application/xml").
        Secret("your-shared-secret").DispatchSync(ctx)
}
```

Event payloads contain byte slices for raw calls and JSON-encoded bytes for JSON calls.

## Delivery IDs

Every request includes a `Webhook-Id` header containing a delivery UUID. It stays the same across retries. Retrieve it before dispatch with `call.ID()`, or set an application-specific ID with `WithID("your-delivery-id")`. `call.URL()` returns the destination.

Set `cfg.IDHeader` to rename the header globally, or to an empty string to disable it. Change `o.IDHeader` per call. An explicitly supplied header with that name takes precedence, regardless of casing.

The default signer authenticates the body only, not the ID or other headers. A delivery ID is not replay protection. Authenticate the request and make processing idempotent on the receiver. The queue job ID returned by `Dispatch` is separate from the webhook ID.

## Timestamps

Set `o.UseTimestamp = true` to include a `Timestamp` header containing the Unix timestamp for the attempt. Rename it with `cfg.TimestampHeader`.

The default signer does not authenticate this header. For replay protection, put a timestamp in the signed payload and have the receiver validate its age.

## Metadata and Horizon tags

Add local context with `Meta(map[string]any{"order_id": 123})`. Metadata is JSON-encoded and available to [event listeners](events.md), but is not sent to the receiver.

Set `cfg.Tags` or `o.Tags` to attach labels to jobs and events. Laravel Go has no PHP Horizon integration. These tags remain application data, not Horizon UI labels.
