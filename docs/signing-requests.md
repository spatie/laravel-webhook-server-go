---
title: Signing requests
weight: 4
---

Share a secret between your application and the receiving application. Pass it to `Secret` when creating a webhook. The package adds a `Signature` header calculated over the prepared body using hexadecimal HMAC-SHA256.

JSON requests are encoded once before dispatch. Raw bodies are not JSON-encoded. Every retry sends the same bytes and signature. The secret is consumed during preparation and is not stored on the queue job.

The receiver should calculate the expected signature over the raw received body and compare decoded signatures with `crypto/hmac.Equal`. The default signer does not authenticate the URL, delivery ID, timestamp header, or other headers.

GET webhooks are an exception to body signing. The payload is sent as explicit query parameters and its JSON representation is signed. Agree on the signed representation with the receiver.

## Change or disable the signature header

Use `cfg.Signer = webhookserver.DefaultSigner{Header: "X-Signature"}` to rename the header, or set `WEBHOOK_SERVER_SIGNATURE_HEADER`. Call `DoNotSign` to send an unsigned webhook. No secret is required and the package does not add a signature header.

## Custom signers

Implement `webhookserver.Signer`:

```go
type CustomSigner struct{}

func (CustomSigner) HeaderName() string { return "X-Custom-Signature" }

func (CustomSigner) Sign(destination string, body []byte, secret string) (string, error) {
    mac := hmac.New(sha256.New, []byte(secret))
    mac.Write([]byte(destination + "\n"))
    mac.Write(body)
    return hex.EncodeToString(mac.Sum(nil)), nil
}
```

Set `cfg.Signer = CustomSigner{}` globally or select it per call with `SignUsing(CustomSigner{})`. The body is already serialized. Do not JSON-encode it again.

## Customize body serialization

Set `Config.Serialize` instead of overriding the PHP job's `generateBody` method:

```go
func Webhooks() laravel.Package {
    return webhookserver.New(func(cfg *webhookserver.Config) {
        cfg.Serialize = func(payload any) ([]byte, error) {
            return json.MarshalIndent(payload, "", "  ")
        }
    })
}
```

This example uses the standard `encoding/json` package. A nil serializer uses the default deterministic JSON snapshot. Raw bodies bypass the serializer.

The package prepares the body before dispatch, signs the result, and sends it unchanged across attempts. The serializer must not depend on worker-only state or the current attempt. HTTP middleware that later changes the body must also update its signature. Go JSON escaping and map order need not match PHP byte for byte. Always verify received bytes rather than re-encoding JSON.
