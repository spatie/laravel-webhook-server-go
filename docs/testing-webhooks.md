---
title: Testing webhooks
weight: 8
---

## Assert HTTP requests

Webhooks use Laravel's HTTP client. Fake the endpoint and dispatch synchronously to inspect a request without making a network call:

```go
func TestSendsOrderWebhook(t *testing.T) {
    client := laraveltest.New(t, laravel.Options{
        Packages: []laravel.Package{webhookserver.New()},
    })
    endpoint := httpclienttest.New(client).PreventStrayRequests().
        Respond("other-app.com/webhooks", httpclienttest.Status(204))

    err := webhookserver.From(client.Context()).Call("https://other-app.com/webhooks").
        Payload(map[string]int{"order_id": 123}).Secret("your-shared-secret").
        DispatchSync(client.Context())
    if err != nil {
        t.Fatal(err)
    }

    endpoint.AssertSent(func(req *httpclienttest.Request) bool {
        return req.Method == "POST" && string(req.Body) == `{"order_id":123}` && req.Header.Get("Signature") != ""
    })
}
```

For queued dispatch, run the job or queue worker in the same application before asserting on the HTTP request. HTTP fakes are not shared with a separate worker process.

## Assert dispatch without executing the job

Use Laravel's queue fake when you only need to assert that your application scheduled a webhook:

```go
queued := queuetest.New(client)
_, err := webhookserver.From(client.Context()).Call("https://other-app.com/webhooks").
    Payload(map[string]int{"order_id": 123}).Secret("your-shared-secret").Dispatch(client.Context())
if err != nil {
    t.Fatal(err)
}
queued.AssertPushed[webhookserver.CallWebhookJob]()
```

To test retry policy, choose a non-sync queue connection with `laraveltest.Queue("database")`, prepare a call and run `client.Attempt(webhookserver.CallWebhookJob{Delivery: delivery})`. Register the host's database driver and queue-table migration. The sync connection intentionally stops after one attempt.

## Contributing to the package

Run `go test -race ./...`, `go vet ./...`, `go mod tidy -diff` and `go mod verify`. Format code with `gofmt -w .`.

The package tests use isolated Laravel applications, real SQLite-backed queue workers, host routes, HTTP fakes and local HTTP/TLS servers. They cover retry boundaries, signed bytes, customization, timestamps, cancellation, raw bodies and queued listener serialization.
