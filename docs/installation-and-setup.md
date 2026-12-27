---
title: Installation and setup
weight: 2
---

## Upgrading to v0.1.4

Upgrade Laravel Go to v0.7.0 with this package. Apply the [v0.6 and v0.7 migration steps](https://github.com/laravel/go-framework/blob/v0.7.0/docs/upgrade.md) in order. Check inferred table and resource parameter names, custom commands and jobs, and decimal comparisons before deploying.

This version requires Go 1.27 or newer and Laravel Go `go.laravel.com v0.7.0`.

Install the module:

```sh
go get github.com/spatie/laravel-webhook-server-go@v0.1.4
```

Install the package explicitly in `bootstrap/app.go`:

```go
import (
    webhookserver "github.com/spatie/laravel-webhook-server-go"
    laravel "go.laravel.com"
)

func Options() laravel.Options {
    return laravel.Options{
        Packages: []laravel.Package{webhookserver.New(func(cfg *webhookserver.Config) {
            cfg.Queue = "webhooks"
            cfg.Tries = 5
        })},
    }
}
```

There is no configuration publishing step. The callback controls the queue, HTTP defaults, signing, delivery ID header, retry policy and TLS verification. Callbacks override environment defaults. See [the complete configuration](https://pkg.go.dev/github.com/spatie/laravel-webhook-server-go#Config).

## Configure a queue worker

Use a real queue connection, such as `database` or `redis`, in production. Set up the connection according to [Laravel Go's queue documentation](https://laravel.com/go/docs/queues). Database queues require Laravel's `queue.CreateTables` migration in the host application. Run a worker:

```sh
laravel queue:work
```

The `sync` connection does not wait or loop through delayed retries. The package schedules retries using Laravel's delayed queue jobs.

Choose a queue and connection globally using `cfg.Queue` and `cfg.Connection`, or override them per call:

```go
func queueWebhook(ctx context.Context) (queue.JobID, error) {
    return webhookserver.From(ctx).Call("https://other-app.com/webhooks").
        Payload(map[string]string{"event": "order.created"}).Secret("your-shared-secret").
        Configure(func(o *webhookserver.Options) {
            o.Connection = "redis"
            o.Queue = "webhooks"
        }).Dispatch(ctx)
}
```
