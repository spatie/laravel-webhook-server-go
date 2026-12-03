package webhookserver

import (
	"context"
	jsonwire "encoding/json"
	"encoding/json/v2"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/event"
	"go.laravel.com/queue"
)

// Delivery contains prepared bytes and policy, never the signing secret or live services.
// Byte slices retain binary bodies through the queue's JSON encoding.
type Delivery struct {
	Options
	ID      string
	URL     string
	Body    []byte
	Payload []byte
	Raw     bool
	Query   url.Values
	Meta    []byte
	Job     string
}

// MarshalJSON uses nanoseconds for durations and retains nil versus empty retry lists.
func (d Delivery) MarshalJSON() ([]byte, error) {
	type wire Delivery
	return jsonwire.Marshal(wire(d))
}

func (d *Delivery) UnmarshalJSON(data []byte) error {
	type wire Delivery
	return jsonwire.Unmarshal(data, (*wire)(d))
}

// Call is a mutable builder. Create a separate call for each concurrent dispatch.
type Call struct {
	service  *Service
	delivery Delivery
	payload  any
	meta     any
	secret   string
	unsigned bool
	signer   Signer
	raw      bool
}

func (s *Service) Call(destination string) *Call {
	o := s.config.Options
	o.Headers = o.Headers.Clone()
	o.Tags = slices.Clone(o.Tags)
	o.RetryableStatuses = slices.Clone(o.RetryableStatuses)
	o.Transport.Proxies = maps.Clone(o.Transport.Proxies)
	o.Transport.NoProxy = slices.Clone(o.Transport.NoProxy)
	return &Call{service: s, delivery: Delivery{Options: o, ID: queue.NewID(), URL: destination, Job: s.config.Job},
		payload: map[string]any{}, signer: s.config.Signer}
}

func (c *Call) Payload(payload any) *Call {
	c.payload, c.raw = payload, false
	return c
}

func (c *Call) RawBody(body []byte) *Call {
	c.payload, c.raw = slices.Clone(body), true
	return c
}

func (c *Call) Secret(secret string) *Call {
	c.secret = secret
	return c
}

func (c *Call) DoNotSign() *Call {
	c.unsigned = true
	return c
}

func (c *Call) SignUsing(signer Signer) *Call {
	c.signer = signer
	return c
}

func (c *Call) WithID(id string) *Call {
	c.delivery.ID = id
	return c
}

func (c *Call) ID() string  { return c.delivery.ID }
func (c *Call) URL() string { return c.delivery.URL }

func (c *Call) Meta(meta any) *Call {
	c.meta = meta
	return c
}

func (c *Call) UseJob(name string) *Call {
	c.delivery.Job = name
	return c
}

func (c *Call) Header(name, value string) *Call {
	if c.delivery.Headers == nil {
		c.delivery.Headers = make(http.Header)
	}
	c.delivery.Headers.Set(name, value)
	return c
}

func (c *Call) Configure(configure func(*Options)) *Call {
	configure(&c.delivery.Options)
	return c
}

// Query sets explicit GET parameters, including repeated or nested bracket keys.
// GET requests sign Payload's JSON representation and send no HTTP body.
func (c *Call) Query(query url.Values) *Call {
	c.delivery.Query = query
	c.delivery.Method = http.MethodGet
	c.payload = query
	return c
}

// Prepare validates and snapshots a call before dispatch. Custom serializers run once.
func (c *Call) Prepare() (Delivery, error) {
	d := c.delivery
	u, err := url.Parse(d.URL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return Delivery{}, fmt.Errorf("webhookserver: an absolute HTTP(S) URL without credentials is required")
	}
	if err := validateOptions(d.Options); err != nil {
		return Delivery{}, err
	}
	if c.service.config.Backoffs[d.Backoff] == nil {
		return Delivery{}, fmt.Errorf("webhookserver: unknown backoff %q", d.Backoff)
	}
	if _, ok := c.service.config.Jobs[d.Job]; !ok {
		return Delivery{}, fmt.Errorf("webhookserver: unknown job %q", d.Job)
	}
	d.Method = strings.ToUpper(d.Method)
	d.Raw = c.raw
	if d.Method == "GET" && (c.raw || d.Query == nil) {
		return Delivery{}, fmt.Errorf("webhookserver: GET calls require Query and cannot use raw bodies")
	}
	if c.raw {
		d.Body = slices.Clone(c.payload.([]byte))
		d.Payload = slices.Clone(d.Body)
	} else {
		d.Payload, err = json.Marshal(c.payload, json.Deterministic(true))
		if err != nil {
			return Delivery{}, fmt.Errorf("webhookserver: payload: %w", err)
		}
		d.Body = slices.Clone(d.Payload)
		if c.service.config.Serialize != nil {
			d.Body, err = c.service.config.Serialize(c.payload)
			if err != nil {
				return Delivery{}, fmt.Errorf("webhookserver: serialize: %w", err)
			}
		}
	}
	d.Meta, err = json.Marshal(c.meta)
	if err != nil {
		return Delivery{}, fmt.Errorf("webhookserver: metadata: %w", err)
	}
	d.Headers = canonicalHeaders(d.Headers)
	if d.IDHeader != "" && !hasHeader(d.Headers, d.IDHeader) {
		d.Headers.Set(d.IDHeader, d.ID)
	}
	if !c.unsigned {
		if c.secret == "" {
			return Delivery{}, fmt.Errorf("webhookserver: a signing secret is required")
		}
		if c.signer == nil {
			return Delivery{}, fmt.Errorf("webhookserver: a signer is required")
		}
		signature, err := c.signer.Sign(d.URL, d.Body, c.secret)
		if err != nil {
			return Delivery{}, err
		}
		d.Headers.Set(c.signer.HeaderName(), signature)
	}
	// Validate names and values before a queued job can reach a worker.
	if err := validateRequest(d); err != nil {
		return Delivery{}, err
	}
	// Queue JSON is also the ownership boundary for slices and maps returned to callers.
	encoded, err := json.Marshal(d)
	if err != nil {
		return Delivery{}, err
	}
	var snapshot Delivery
	err = json.Unmarshal(encoded, &snapshot)
	return snapshot, err
}

func (c *Call) Dispatch(ctx context.Context) (queue.JobID, error) { return c.dispatch(ctx, false) }

func (c *Call) DispatchSync(ctx context.Context) error {
	_, err := c.dispatch(ctx, true)
	return err
}

func (c *Call) DispatchIf(ctx context.Context, condition bool) (queue.JobID, error) {
	if !condition {
		return "", nil
	}
	return c.Dispatch(ctx)
}
func (c *Call) DispatchUnless(ctx context.Context, condition bool) (queue.JobID, error) {
	return c.DispatchIf(ctx, !condition)
}
func (c *Call) DispatchSyncIf(ctx context.Context, condition bool) error {
	if !condition {
		return nil
	}
	return c.DispatchSync(ctx)
}
func (c *Call) DispatchSyncUnless(ctx context.Context, condition bool) error {
	return c.DispatchSyncIf(ctx, !condition)
}

func (c *Call) dispatch(ctx context.Context, sync bool) (queue.JobID, error) {
	d, err := c.Prepare()
	if err != nil {
		return "", err
	}
	job := c.service.config.Jobs[d.Job].Make(d)
	if sync {
		return "", queue.DispatchSync(ctx, job)
	}
	if err := event.Dispatch(ctx, DispatchingWebhookCallEvent{Delivery: d}); err != nil {
		return "", err
	}
	q := queue.OnQueue(d.Queue)
	if d.Connection != "" {
		q = q.OnConnection(d.Connection)
	}
	return q.Dispatch(ctx, job)
}

func canonicalHeaders(headers http.Header) http.Header {
	result := make(http.Header, len(headers))
	for name, values := range headers {
		result[http.CanonicalHeaderKey(name)] = slices.Clone(values)
	}
	return result
}

func hasHeader(headers http.Header, name string) bool {
	for key := range headers {
		if strings.EqualFold(key, name) {
			return true
		}
	}
	return false
}
