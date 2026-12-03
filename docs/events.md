---
title: Events
weight: 7
---

The package fires these native Laravel events in the `webhookserver` package:

- `DispatchingWebhookCallEvent` before dispatching the webhook to the queue. Synchronous dispatch does not fire it.
- `WebhookCallSucceededEvent` when the receiver returned a final `2xx` response.
- `WebhookCallFailedEvent` when an attempt failed, whether or not another attempt will follow.
- `FinalWebhookCallFailedEvent` when no further delivery attempts will be made.

All events expose `Delivery`, containing `Method`, `URL`, `Payload`, `Body`, `Headers`, `Meta`, `Tags` and `ID`. The ID stays the same across attempts. Headers include the signature when signing is enabled. Raw payloads are byte slices. JSON payloads and metadata are JSON-encoded byte slices. Decode them into your application's typed values when needed.

Result events embed `Result`, which also exposes:

- `Attempt`, the attempt number starting at one.
- `Response`, a buffered snapshot or nil when no response was received.
- `ErrorType` and `ErrorMessage`, empty for a successful attempt.
- `Elapsed`, the measured attempt duration.

`Response` contains `Status`, `Header`, `Body` and the final `URL`. Bodies are readable repeatedly without consuming a stream. HTTP failures report `*httpclient.StatusError`. Connection failures report `*httpclient.ConnectionError`. Go uses buffered results and elapsed time rather than Guzzle cookies, PSR streams or handler-specific transfer statistics. A custom `Config.Client` can install native HTTP tracing for more detailed metrics.

Register listeners explicitly:

```go
func FailureListeners() []laravel.Listener {
    return []laravel.Listener{
        laravel.Listen(func(ctx context.Context, e webhookserver.FinalWebhookCallFailedEvent) error {
            slog.WarnContext(ctx, "Webhook delivery failed", "id", e.Delivery.ID, "attempt", e.Attempt)
            return nil
        }),
    }
}
```

## Queued listeners

Use `laravel.ListenQueued` with a constructor that copies the event into your own serializable job. Laravel registers the listener job type automatically:

```go
type RecordDelivery struct {
    Event webhookserver.WebhookCallSucceededEvent
}

func (j RecordDelivery) Handle(ctx context.Context) error {
    slog.InfoContext(ctx, "Webhook delivered", "id", j.Event.Delivery.ID, "status", j.Event.Response.Status)
    return nil
}

func DeliveryListeners() []laravel.Listener {
    return []laravel.Listener{
        laravel.ListenQueued(func(e webhookserver.WebhookCallSucceededEvent) RecordDelivery {
            return RecordDelivery{Event: e}
        }),
    }
}
```

Jobs and events preserve binary bodies as base64 JSON values. Metadata must be JSON-serializable.

Encoding is not encryption. Queue messages contain signed bodies, headers, metadata and responses. Check queue size limits and protect access to sensitive data. The signing secret is not part of the prepared delivery.

## Handling delivery failures

Listen to `WebhookCallFailedEvent` for every failed attempt, or `FinalWebhookCallFailedEvent` to act only when delivery has stopped. Enable `ThrowOnFailure` to mark the native queue job as failed and return its error on final failure.

Use queued listeners for slow work.
