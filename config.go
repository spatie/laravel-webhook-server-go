// Package webhookserver sends signed webhooks through Laravel Go's queue and HTTP client.
package webhookserver

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclient"
)

// Options are serializable defaults that can also be changed for each call.
type Options struct {
	Method          string
	Queue           string
	Connection      string
	Tries           int
	Timeout         time.Duration
	Headers         http.Header
	IDHeader        string
	TimestampHeader string
	UseTimestamp    bool
	Tags            []string
	Backoff         string
	// Nil retries every unsuccessful status. An empty non-nil slice retries none.
	RetryableStatuses []int
	RespectRetryAfter bool
	Jitter            bool
	ThrowOnFailure    bool
	Transport         TransportOptions
}

// Signer authenticates the already serialized body, optionally including the URL.
type Signer interface {
	HeaderName() string
	Sign(url string, body []byte, secret string) (string, error)
}

// DefaultSigner computes a hexadecimal HMAC-SHA256 over the body only.
type DefaultSigner struct{ Header string }

func (s DefaultSigner) HeaderName() string {
	if s.Header == "" {
		return "Signature"
	}
	return s.Header
}

func (DefaultSigner) Sign(_ string, body []byte, secret string) (string, error) {
	h := hmac.New(sha256.New, []byte(secret))
	_, _ = h.Write(body)
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ExponentialBackoff returns 10, 100, 1000, 10000, then 100000 seconds.
func ExponentialBackoff(attempt int) time.Duration {
	delay := 1
	for range min(max(attempt, 0), 5) {
		delay *= 10
	}
	return time.Duration(delay) * time.Second
}

// JobFactory constructs a native job and supplies its type for worker registration.
type JobFactory struct {
	Prototype any
	Make      func(Delivery) any
}

// Job binds a typed native job constructor to its worker registration.
func Job[J interface{ Handle(context.Context) error }](makeJob func(Delivery) J) JobFactory {
	var prototype J
	return JobFactory{Prototype: prototype, Make: func(d Delivery) any { return makeJob(d) }}
}

// Config keeps runtime services out of serialized jobs. Configure it on every worker.
type Config struct {
	Options
	Signer Signer
	// Serialize replaces deterministic JSON body encoding. Nil uses the payload snapshot.
	Serialize func(any) ([]byte, error)
	Backoffs  map[string]func(int) time.Duration
	Jobs      map[string]JobFactory
	Job       string
	// Client can customize transport, redirects and hooks without bypassing HTTP fakes.
	Client func(context.Context, Delivery, *httpclient.Client) (*httpclient.Client, error)
	// ShouldStop replaces the PHP job's shouldBeRemovedFromQueue extension point.
	ShouldStop func(context.Context, Result) bool
}

// DefaultConfig returns independent mutable defaults for one application.
func DefaultConfig() Config {
	return Config{
		Options: Options{Method: "POST", Queue: "default", Tries: 3, Timeout: 3 * time.Second,
			Headers: http.Header{"Content-Type": {"application/json"}}, IDHeader: "Webhook-Id",
			TimestampHeader: "Timestamp", Backoff: "exponential"},
		Signer:   DefaultSigner{},
		Backoffs: map[string]func(int) time.Duration{"exponential": ExponentialBackoff},
		Jobs:     map[string]JobFactory{"default": Job(func(d Delivery) CallWebhookJob { return CallWebhookJob{Delivery: d} })},
		Job:      "default",
	}
}

// Package installs app-scoped services and the configured native job types.
type Package struct{ configure []func(*Config) }

func New(configure ...func(*Config)) *Package { return &Package{configure: configure} }

func (p *Package) Register(app *laravel.Registrar) error {
	cfg := DefaultConfig()
	env := app.Env()
	cfg.Queue = env.String("WEBHOOK_SERVER_QUEUE", cfg.Queue)
	cfg.Connection = env.String("WEBHOOK_SERVER_CONNECTION", "")
	cfg.Method = env.String("WEBHOOK_SERVER_HTTP_VERB", cfg.Method)
	cfg.Tries = env.Int("WEBHOOK_SERVER_TRIES", cfg.Tries)
	cfg.Timeout = time.Duration(env.Int("WEBHOOK_SERVER_TIMEOUT_IN_SECONDS", 3)) * time.Second
	cfg.RespectRetryAfter = env.Bool("WEBHOOK_SERVER_RESPECT_RETRY_AFTER", false)
	cfg.Jitter = env.Bool("WEBHOOK_SERVER_RETRY_WITH_JITTER", false)
	cfg.ThrowOnFailure = env.Bool("WEBHOOK_SERVER_THROW_EXCEPTION_ON_FAILURE", false)
	cfg.Transport.InsecureSkipVerify = !env.Bool("WEBHOOK_SERVER_VERIFY_SSL", true)
	cfg.Transport.Proxy = env.String("WEBHOOK_SERVER_PROXY", "")
	cfg.IDHeader = env.String("WEBHOOK_SERVER_ID_HEADER", cfg.IDHeader)
	cfg.TimestampHeader = env.String("WEBHOOK_SERVER_TIMESTAMP_HEADER", cfg.TimestampHeader)
	cfg.Signer = DefaultSigner{Header: env.String("WEBHOOK_SERVER_SIGNATURE_HEADER", "Signature")}
	for _, configure := range p.configure {
		configure(&cfg)
	}
	if err := validateOptions(cfg.Options); err != nil {
		return err
	}
	if cfg.Signer == nil || cfg.Backoffs[cfg.Backoff] == nil {
		return fmt.Errorf("webhookserver: signer and selected backoff are required")
	}
	if _, ok := cfg.Jobs[cfg.Job]; !ok {
		return fmt.Errorf("webhookserver: unknown job %q", cfg.Job)
	}
	for name, factory := range cfg.Jobs {
		if factory.Prototype == nil || factory.Make == nil {
			return fmt.Errorf("webhookserver: invalid job %q", name)
		}
		app.Jobs(factory.Prototype)
	}
	app.Services(&Service{config: cfg})
	return nil
}

type Service struct{ config Config }

func From(ctx context.Context) *Service { return laravel.ServicesOf[*Service](ctx) }

func validateOptions(o Options) error {
	if o.Tries < 1 || o.Timeout <= 0 {
		return fmt.Errorf("webhookserver: tries and timeout must be positive")
	}
	return nil
}
