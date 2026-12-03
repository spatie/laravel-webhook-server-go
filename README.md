# Send webhooks in Laravel Go apps

[![Latest version](https://img.shields.io/github/v/release/spatie/laravel-webhook-server-go?style=flat-square)](https://github.com/spatie/laravel-webhook-server-go/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/spatie/laravel-webhook-server-go/ci.yml?branch=main&style=flat-square)](https://github.com/spatie/laravel-webhook-server-go/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/spatie/laravel-webhook-server-go.svg)](https://pkg.go.dev/github.com/spatie/laravel-webhook-server-go)

This package sends webhooks from your Laravel Go application. It signs requests, retries failed deliveries through Laravel's queue, and fires events so you can track each attempt.

## Support us

[<img src="https://spatie.be/github-ad-image/laravel-webhook-server-go.jpg" alt="Support Spatie's open source work" width="419px" />](https://spatie.be/github-ad-click/laravel-webhook-server-go)

We invest a lot of resources into creating [best in class open source packages](https://spatie.be/open-source). You can support us by [buying one of our paid products](https://spatie.be/open-source/support-us).

We highly appreciate you sending us a postcard from your hometown, mentioning which of our package(s) you are using. You'll find our address on [our contact page](https://spatie.be/about-us). We publish all received postcards on [our virtual postcard wall](https://spatie.be/open-source/postcards).

## Installation

Requires Go 1.27 or newer and Laravel Go `go.laravel.com v0.1.0`.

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
        Packages: []laravel.Package{ webhookserver.New() },
    }
}
```

## Usage

```go
func sendWebhook(ctx context.Context) (queue.JobID, error) {
    return webhookserver.From(ctx).
        Call("https://other-app.com/webhooks").
        Payload(map[string]any{"event": "order.created", "order_id": 123}).
        Secret("your-shared-secret").
        Dispatch(ctx)
}
```

In a handler, pass its request as the context. From a job or listener, pass its `ctx`.

Only final `2xx` responses succeed. The default is three attempts, with delayed retries after 10 and 100 seconds. Use a production queue connection and run `laravel queue:work`. `DispatchSync` performs one attempt without waiting or looping.

Read about [sending webhooks](docs/sending-webhooks.md), [signing requests](docs/signing-requests.md), [retrying failed webhooks](docs/retrying-failed-webhooks.md), [transport options](docs/transport-options.md), [events](docs/events.md) and [testing webhooks](docs/testing-webhooks.md).

See the [documentation](https://spatie.be/docs/laravel-webhook-server-go/v1/introduction).

## Testing

```sh
go test -race ./...
```

## Changelog

Please see [CHANGELOG](CHANGELOG.md) for more information on what has changed recently.

## Contributing

Please see [CONTRIBUTING](CONTRIBUTING.md) for details. Coding agents should read [AGENTS.md](AGENTS.md) and load the relevant skills in `.agents/skills/`.

## Security Vulnerabilities

Please review [our security policy](SECURITY.md) on how to report security vulnerabilities.

## Credits

- [Freek Van der Herten](https://github.com/freekmurze)
- [All Contributors](https://github.com/spatie/laravel-webhook-server-go/graphs/contributors)

## License

The MIT License (MIT). Please see [License File](LICENSE.md) for more information.
