---
title: Differences from PHP
weight: 9
---

## Requirements and deployment

The Go package requires Go 1.27 and Laravel Go v0.1.0. Register `webhookserver.New()` in your application. Configuration uses callbacks rather than a published PHP file.

PHP and Go queue payloads are not interchangeable. Let pending PHP jobs finish before switching applications.

## Custom signers receive the serialized body

Implement `Signer` with `HeaderName` and `Sign`. The latter receives the URL, prepared bytes and secret. Replace `Config.Serialize` to customize body encoding. The prepared body is signed and sent unchanged on each attempt.

Go JSON encoding can differ from PHP. Receivers should verify the raw received bytes rather than re-encoding JSON. GET requests use explicit `url.Values`. See [sending webhooks](sending-webhooks.md#change-the-http-verb-and-headers).

## Response and exception types

Methods return Go errors. Result events contain a buffered response with its status, headers, body and final URL. They expose elapsed time instead of Guzzle transfer statistics. Bodies remain readable after queue serialization.

## Custom HTTP clients and jobs

Use `Config.Client` to customize requests and transports. Build from the supplied client to retain Laravel's HTTP fakes and hooks.

Register a custom job constructor when you need to change delivery handling:

```go
type CustomWebhookJob struct {
    webhookserver.CallWebhookJob
}

func (j CustomWebhookJob) Handle(ctx context.Context) error {
    j.Delivery.Headers.Set("X-Source", "custom-job")
    return j.CallWebhookJob.Handle(ctx)
}

func Webhooks() laravel.Package {
    return webhookserver.New(func(cfg *webhookserver.Config) {
        cfg.Jobs["custom"] = webhookserver.Job(func(d webhookserver.Delivery) CustomWebhookJob {
            return CustomWebhookJob{CallWebhookJob: webhookserver.CallWebhookJob{Delivery: d}}
        })
        cfg.Job = "custom"
    })
}
```

Call `UseJob("custom")` to select a registered job per delivery. Register custom jobs on every worker. `Config.ShouldStop` replaces PHP's `shouldBeRemovedFromQueue` hook. Named `Config.Backoffs` functions replace backoff classes.

## HTTP behavior and application-wide configuration

Go follows its standard redirect policy of up to ten redirects instead of Guzzle's policy. There is no cookie jar. Explicit transport options override the corresponding framework settings.

Mutual TLS and custom CA bundles use PEM files readable by workers. For encrypted private keys, load and decrypt them in application configuration and supply an in-memory transport through `Config.Client`.

Tags remain on jobs and events, but there is no PHP Horizon integration.
