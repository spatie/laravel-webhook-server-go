---
title: Transport options
weight: 6
---

## Proxies

Configure `cfg.Transport.Proxy` globally or set `o.Transport.Proxy` for a call. `Transport.Proxies` maps URL schemes to proxy URLs and `NoProxy` lists exact hostnames or dot-prefixed domain suffixes to bypass. Go's environment proxy defaults apply when no explicit proxy is selected.

```go
func sendThroughProxy(ctx context.Context) error {
    return webhookserver.From(ctx).Call("https://other-app.com/webhooks").
        Payload(map[string]string{"key": "value"}).Secret("your-shared-secret").
        Configure(func(o *webhookserver.Options) {
            o.Transport.Proxy = "http://proxy.server:3128"
            o.Transport.NoProxy = []string{"internal.example.com", ".example.net"}
        }).DispatchSync(ctx)
}
```

## Mutual TLS

Mutual TLS authenticates both parties. Your application verifies the endpoint's server certificate, and the endpoint verifies your application's client certificate.

```go
func sendWithMutualTLS(ctx context.Context) error {
    return webhookserver.From(ctx).Call("https://other-app.com/webhooks").
        Payload(map[string]string{"event": "order.created"}).Secret("your-shared-secret").
        Configure(func(o *webhookserver.Options) {
            o.Transport.Certificate = "certificates/client.pem"
            o.Transport.PrivateKey = "certificates/client-key.pem"
            o.Transport.CAFile = "certificates/ca.pem"
        }).DispatchSync(ctx)
}
```

Files must be readable by the worker. Certificate and key files use Go's `tls.LoadX509KeyPair` PEM format. Encrypted key passphrases are not queued. Decrypt keys in application code and inject an in-memory `tls.Certificate` through `Config.Client` when needed. Never put private key bytes or passphrases in queue data.

## TLS verification

HTTPS certificates are verified by default. A verification failure fails the attempt. `Transport.CAFile` selects a custom PEM trust bundle. Avoid disabling verification. If necessary, explicitly set `Transport.InsecureSkipVerify = true` for that destination.

## Laravel HTTP configuration

Laravel HTTP fakes, hooks and global headers apply to webhook requests. The package sets the request timeout, disables inner HTTP retries and applies explicit transport options. Do not add retries through hooks if you expect one HTTP request per queue attempt.

Go's default redirects, TLS and proxy behavior replace Guzzle-specific options. There is no cookie jar. The package disables the framework's implicit connection-only timeout in favor of the configured total timeout. Explicit per-call transports close connections rather than retaining a new pool for every delivery.

Use `Config.Client` to replace the PHP job's `createRequest` and `requestOptions` extension points:

```go
func Webhooks() laravel.Package {
    return webhookserver.New(func(cfg *webhookserver.Config) {
        cfg.Client = func(ctx context.Context, d webhookserver.Delivery, client *httpclient.Client) (*httpclient.Client, error) {
            return client.CheckRedirect(func(*http.Request, []*http.Request) error {
                return http.ErrUseLastResponse
            }), nil
        }
    })
}
```

Build from the supplied client to preserve the application's HTTP fakes and hooks. For shared connection pools or custom certificate loading, construct a transport once in application configuration and return `client.Transport(transport)`.
