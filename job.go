package webhookserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/event"
	"go.laravel.com/httpclient"
	"go.laravel.com/queue"
)

type DispatchingWebhookCallEvent struct{ Delivery Delivery }

// Response is a serializable, buffered HTTP result suitable for queued listeners.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
	URL    string
}

// Result snapshots one attempt, with elapsed time rather than Guzzle-specific statistics.
type Result struct {
	Delivery     Delivery
	Attempt      int
	Response     *Response
	ErrorType    string
	ErrorMessage string
	Elapsed      time.Duration
}

func (r Result) MarshalJSON() ([]byte, error) {
	type wire Result
	return json.Marshal(wire(r))
}

func (r *Result) UnmarshalJSON(data []byte) error {
	type wire Result
	return json.Unmarshal(data, (*wire)(r))
}

type WebhookCallSucceededEvent struct{ Result }
type WebhookCallFailedEvent struct{ Result }
type FinalWebhookCallFailedEvent struct{ Result }

// CallWebhookJob runs one native queue attempt. Custom jobs may embed it or delegate Handle.
type CallWebhookJob struct{ Delivery Delivery }

func (j CallWebhookJob) JobOptions() queue.Options {
	return queue.Options{Tries: j.Delivery.Tries, Timeout: j.Delivery.Timeout + time.Minute, Queue: j.Delivery.Queue}
}

func (j CallWebhookJob) Handle(ctx context.Context) error {
	d := j.Delivery
	cfg := From(ctx).config
	attempt := queue.AttemptOf(ctx)
	number := attempt.Number()
	synchronous := attempt.Connection() == "sync" || !queue.From(ctx).Delays(attempt.Connection())
	d.Headers = d.Headers.Clone()
	if d.UseTimestamp {
		d.Headers.Set(d.TimestampHeader, strconv.FormatInt(date.Now(ctx).Unix(), 10))
	}
	started := time.Now()
	response, err := send(ctx, d, cfg)
	result := Result{Delivery: d, Attempt: number, Elapsed: time.Since(started)}
	if response != nil {
		result.Response = &Response{Status: response.Status, Header: response.Header.Clone(), Body: response.Body, URL: response.URL.String()}
		if err == nil {
			err = response.EnsureSuccessful()
		}
	}
	if err == nil {
		return event.Dispatch(ctx, WebhookCallSucceededEvent{Result: result})
	}
	result.ErrorType = fmt.Sprintf("%T", err)
	result.ErrorMessage = err.Error()
	if err := event.Dispatch(ctx, WebhookCallFailedEvent{Result: result}); err != nil {
		return err
	}
	retryable := response == nil || d.RetryableStatuses == nil
	for _, status := range d.RetryableStatuses {
		retryable = retryable || response != nil && response.Status == status
	}
	stop := cfg.ShouldStop != nil && cfg.ShouldStop(ctx, result)
	if synchronous || number >= d.Tries || !retryable || stop {
		if err := event.Dispatch(ctx, FinalWebhookCallFailedEvent{Result: result}); err != nil {
			return err
		}
		if d.ThrowOnFailure {
			return queue.Fail(err)
		}
		return queue.Delete()
	}
	backoff := cfg.Backoffs[d.Backoff]
	if backoff == nil {
		return queue.Fail(fmt.Errorf("webhookserver: unknown worker backoff %q", d.Backoff))
	}
	delay := backoff(number)
	if delay < 0 {
		return queue.Fail(fmt.Errorf("webhookserver: backoff must not be negative"))
	}
	if d.Jitter && delay > 0 {
		delay = time.Duration(rand.Uint64N(uint64(delay) + 1))
	}
	if d.RespectRetryAfter && response != nil {
		delay = max(delay, retryAfter(response.Header.Get("Retry-After"), date.Now(ctx)))
	}
	return queue.Release(delay)
}

func retryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	if value != "" && strings.IndexFunc(value, func(r rune) bool { return r < '0' || r > '9' }) == -1 {
		seconds, err := strconv.ParseUint(value, 10, 64)
		if err == nil && seconds <= uint64((1<<63-1)/int64(time.Second)) {
			return time.Duration(seconds) * time.Second
		}
		return 0
	}
	if parsed, err := http.ParseTime(value); err == nil {
		return max(0, parsed.Sub(now))
	}
	return 0
}

func send(ctx context.Context, d Delivery, cfg Config) (*httpclient.Response, error) {
	client := httpclient.Timeout(d.Timeout).ConnectTimeout(0).Retry(1)
	var err error
	client, err = d.Transport.apply(client)
	if err != nil {
		return nil, err
	}
	if cfg.Client != nil {
		client, err = cfg.Client(ctx, d, client)
		if err != nil {
			return nil, err
		}
	}
	if d.Method == "GET" {
		client = client.Query(d.Query)
	} else {
		client = client.Body(d.Body, d.Headers.Get("Content-Type"))
	}
	for name, values := range d.Headers {
		// Header's public API accepts one value, while this hook preserves repeated values.
		client = client.BeforeSending(func(req *http.Request) error { req.Header[name] = values; return nil })
	}
	response, err := client.Send(ctx, d.Method, d.URL)
	var status *httpclient.StatusError
	if errors.As(err, &status) {
		response = status.Response
	}
	return response, err
}
