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
        mac := hmac.New(sha256.New, []byte("your-shared-secret"))
        mac.Write([]byte(`{"order_id":123}`))
        signature := hex.EncodeToString(mac.Sum(nil))
        return req.URL == "https://other-app.com/webhooks" && req.Method == "POST" &&
            string(req.Body) == `{"order_id":123}` && req.Header.Get("Signature") == signature
    })
}
```

For queued dispatch, run the job or queue worker in the same application before asserting on the HTTP request. HTTP fakes are not shared with a separate worker process.

## Assert dispatch without executing the job

Use Laravel's queue fake when you only need to assert that your application scheduled a webhook:

```go
func TestQueuesOrderWebhook(t *testing.T) {
    client := laraveltest.New(t, laravel.Options{
        Packages: []laravel.Package{webhookserver.New()},
    })
    queued := queuetest.New(client)
    _, err := webhookserver.From(client.Context()).Call("https://other-app.com/webhooks").
        Payload(map[string]int{"order_id": 123}).Secret("your-shared-secret").Dispatch(client.Context())
    if err != nil {
        t.Fatal(err)
    }
    queued.AssertPushed[webhookserver.CallWebhookJob]()
}
```

## Contributing to the package

Run `go test -race ./...`, `go vet ./...`, `go mod tidy -diff` and `go mod verify`. Format code with `gofmt -w .`.
