---
title: Installation and setup
weight: 2
---

This version requires Go 1.27 or newer and Laravel Go `go.laravel.com v0.1.0`.

Install the module:

```sh
go get github.com/spatie/laravel-webhook-server-go@v0.1.1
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

Adding the module alone does not activate the package. There is no configuration publishing step or package-tools dependency.

Callbacks run after environment defaults. Each registration creates fresh application-scoped state. Configure replacement signers, serializers, jobs and backoffs on every web and worker process. Do not try to replace the service by registering another value of the same type. Laravel Go v0.1.0 returns the first matching service.

See [Config and Options](https://pkg.go.dev/github.com/spatie/laravel-webhook-server-go#Config) for all settings. The environment defaults are:

| Variable | Default |
| --- | --- |
| `WEBHOOK_SERVER_QUEUE` | `default` |
| `WEBHOOK_SERVER_CONNECTION` | Application default |
| `WEBHOOK_SERVER_HTTP_VERB` | `POST` |
| `WEBHOOK_SERVER_TRIES` | `3` |
| `WEBHOOK_SERVER_TIMEOUT_IN_SECONDS` | `3` |
| `WEBHOOK_SERVER_SIGNATURE_HEADER` | `Signature` |
| `WEBHOOK_SERVER_ID_HEADER` | `Webhook-Id`, empty disables it |
| `WEBHOOK_SERVER_TIMESTAMP_HEADER` | `Timestamp` |
| `WEBHOOK_SERVER_RESPECT_RETRY_AFTER` | `false` |
| `WEBHOOK_SERVER_RETRY_WITH_JITTER` | `false` |
| `WEBHOOK_SERVER_THROW_EXCEPTION_ON_FAILURE` | `false` |
| `WEBHOOK_SERVER_VERIFY_SSL` | `true` |
| `WEBHOOK_SERVER_PROXY` | Unset |

Invalid typed environment values stop application startup. Other defaults include JSON Content-Type, the default HMAC signer, exponential backoff, all unsuccessful statuses retryable, no timestamp, no tags and certificate verification enabled.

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
