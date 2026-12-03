package webhookserver_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	webhookserver "github.com/spatie/laravel-webhook-server-go"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/eventtest"
	"go.laravel.com/httpclient"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queue"
	"go.laravel.com/queuetest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func app(t testing.TB, configure ...func(*webhookserver.Config)) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{webhookserver.New(configure...)}})
}

func prepare(t testing.TB, call *webhookserver.Call) webhookserver.Delivery {
	t.Helper()
	delivery, err := call.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	return delivery
}

func signature(body []byte) string {
	h := hmac.New(sha256.New, []byte("secret"))
	_, _ = h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

func TestSendsSignedWebhookThroughHostRoute(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{webhookserver.New()},
		Routes: laravel.Routes{Bare: func(route *routing.Router, _ *config.Config) {
			route.Post("/orders", func(r *web.Request) *web.Response {
				err := webhookserver.From(r).Call("https://receiver.test/webhooks").
					Payload(map[string]any{"order_id": 123}).Secret("secret").WithID("delivery-123").DispatchSync(r)
				if err != nil {
					return web.Fail(err)
				}
				return web.NoContent()
			})
		}},
		HTTP: func(c *httpclient.Client) *httpclient.Client { return c.Header("X-Global", "kept") },
	})
	fake := httpclienttest.New(client).PreventStrayRequests().Respond("receiver.test/*", httpclienttest.Status(204))
	events := eventtest.New(client)
	client.PostJSON("/orders", map[string]any{}).AssertNoContent()
	fake.AssertSentCount(1)
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Method == "POST" && string(req.Body) == `{"order_id":123}` && req.HasHeader("Signature", signature(req.Body)) &&
			req.HasHeader("Webhook-Id", "delivery-123") && req.HasHeader("X-Global", "kept")
	})
	events.AssertDispatched[webhookserver.WebhookCallSucceededEvent]()
	events.AssertNotDispatched[webhookserver.DispatchingWebhookCallEvent]()
}

func TestRawBinaryGETAndHeaderOptions(t *testing.T) {
	client := app(t)
	fake := httpclienttest.New(client).Respond("*", httpclienttest.Status(200))
	ctx := client.Context()
	body := []byte{0, 255, 128, '<', 'x', '>'}
	call := webhookserver.From(ctx).Call("https://receiver.test/raw").RawBody(body).Secret("secret").
		Header("content-type", "application/octet-stream").Header("webhook-id", "explicit").
		Configure(func(o *webhookserver.Options) { o.Method = "put"; o.Headers["X-Multi"] = []string{"a", "b"} })
	if err := call.DispatchSync(ctx); err != nil {
		t.Fatal(err)
	}
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Method == "PUT" && bytes.Equal(req.Body, body) && req.HasHeader("Signature", signature(body)) &&
			req.HasHeader("Content-Type", "application/octet-stream") && req.HasHeader("Webhook-Id", "explicit") && len(req.Header.Values("X-Multi")) == 2
	})
	if err := webhookserver.From(ctx).Call("https://receiver.test/search?existing=1").
		Query(url.Values{"tag": {"a", "b c"}}).DoNotSign().
		Configure(func(o *webhookserver.Options) { o.IDHeader = "" }).DispatchSync(ctx); err != nil {
		t.Fatal(err)
	}
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		u, err := url.Parse(req.URL)
		return err == nil && req.Method == "GET" && len(req.Body) == 0 && u.Query().Get("existing") == "1" &&
			len(u.Query()["tag"]) == 2 && u.Query()["tag"][1] == "b c" && req.Header.Get("Signature") == "" && req.Header.Get("Webhook-Id") == ""
	})
	if err := webhookserver.From(ctx).Call("https://receiver.test/search").
		Query(url.Values{"q": {"hello"}}).Payload(map[string]string{"q": "hello"}).Secret("secret").DispatchSync(ctx); err != nil {
		t.Fatal(err)
	}
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Method == "GET" && req.HasHeader("Signature", signature([]byte(`{"q":"hello"}`)))
	})
}

func TestValidationAndConditionalDispatch(t *testing.T) {
	client := app(t)
	ctx := client.Context()
	queued := queuetest.New(client)
	service := webhookserver.From(ctx)
	for name, call := range map[string]*webhookserver.Call{
		"url":     service.Call("").Secret("secret"),
		"secret":  service.Call("https://receiver.test"),
		"payload": service.Call("https://receiver.test").Payload(make(chan int)).DoNotSign(),
		"raw GET": service.Call("https://receiver.test").Query(url.Values{}).RawBody([]byte("x")).DoNotSign(),
		"header":  service.Call("https://receiver.test").Header("X-Bad", "a\nb").DoNotSign(),
		"job":     service.Call("https://receiver.test").UseJob("missing").DoNotSign(),
		"backoff": service.Call("https://receiver.test").DoNotSign().Configure(func(o *webhookserver.Options) { o.Backoff = "missing" }),
		"tries":   service.Call("https://receiver.test").DoNotSign().Configure(func(o *webhookserver.Options) { o.Tries = 0 }),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := call.Dispatch(ctx); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
	if _, err := service.Call("").DispatchIf(ctx, false); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Call("").DispatchUnless(ctx, true); err != nil {
		t.Fatal(err)
	}
	if err := service.Call("").DispatchSyncIf(ctx, false); err != nil {
		t.Fatal(err)
	}
	if err := service.Call("").DispatchSyncUnless(ctx, true); err != nil {
		t.Fatal(err)
	}
	queued.AssertNothingPushed()
}

func queuedApp(t *testing.T, configure ...func(*webhookserver.Config)) *laraveltest.Client {
	t.Helper()
	cfg := laraveltest.Config()
	cfg.Database.URL = "sqlite::memory:"
	return laraveltest.New(t, laravel.Options{Config: cfg,
		Packages:   []laravel.Package{webhookserver.New(configure...)},
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{{Name: "create_jobs", Run: queue.CreateTables}},
	}, laraveltest.RefreshDatabase, laraveltest.Queue("database"))
}

func TestQueuedRetriesUseImmutableBytesAndApplicationTime(t *testing.T) {
	client := queuedApp(t)
	client.TravelTo(time.Date(2042, 5, 6, 7, 8, 9, 0, time.UTC))
	ctx := client.Context()
	events := eventtest.New(client)
	fake := httpclienttest.New(client).Respond("*", httpclienttest.NewSequence(httpclienttest.Status(503), httpclienttest.Status(200)))
	payload := map[string]int{"order": 42}
	call := webhookserver.From(ctx).Call("https://receiver.test").Payload(payload).Secret("secret").
		Meta(map[string]string{"local": "only"}).Configure(func(o *webhookserver.Options) { o.UseTimestamp = true; o.Tags = []string{"billing"} })
	if _, err := call.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	payload["order"] = 99
	fake.AssertNothingSent()
	worker, err := queue.From(ctx).Worker("database")
	if err != nil {
		t.Fatal(err)
	}
	run := func(want queue.Outcome) {
		t.Helper()
		job, err := worker.Reserve(ctx, []string{"default"})
		if err != nil || job == nil {
			t.Fatalf("reserve: %v, job %v", err, job)
		}
		result, err := worker.Process(ctx, job)
		if err != nil || result.Outcome != want {
			t.Fatalf("process: %+v, %v", result, err)
		}
	}
	run(queue.Released)
	client.Travel(9 * time.Second)
	if job, err := worker.Reserve(ctx, []string{"default"}); err != nil || job != nil {
		t.Fatalf("retry became available too early: %v, %v", job, err)
	}
	client.Travel(time.Second)
	run(queue.Succeeded)
	fake.AssertSentCount(2)
	for index, req := range fake.Sent() {
		if string(req.Body) != `{"order":42}` || !req.HasHeader("Signature", signature(req.Body)) || !req.HasHeader("Webhook-Id", call.ID()) {
			t.Fatalf("attempt %d changed signed data: %+v", index+1, req)
		}
	}
	if fake.Sent()[0].Header.Get("Timestamp") != "2282972889" || fake.Sent()[1].Header.Get("Timestamp") != "2282972899" {
		t.Fatalf("timestamps: %v, %v", fake.Sent()[0].Header, fake.Sent()[1].Header)
	}
	events.AssertDispatchedTimes[webhookserver.DispatchingWebhookCallEvent](1)
	events.AssertDispatchedTimes[webhookserver.WebhookCallFailedEvent](1)
	events.AssertDispatched(func(e webhookserver.WebhookCallSucceededEvent) bool {
		return e.Attempt == 2 && e.Response.Status == 200 && string(e.Delivery.Meta) == `{"local":"only"}`
	})
	events.AssertNotDispatched[webhookserver.FinalWebhookCallFailedEvent]()
}

func TestRetryPolicyAndFinalFailures(t *testing.T) {
	for _, tc := range []struct {
		name     string
		answer   httpclienttest.Answer
		statuses []int
		number   int
		throw    bool
		want     queue.Outcome
	}{
		{"default retries 302", httpclienttest.Status(302), nil, 1, false, queue.Released},
		{"default retries 500", httpclienttest.Status(500), nil, 2, false, queue.Released},
		{"allowlist retries 429", httpclienttest.Status(429), []int{429, 503}, 1, false, queue.Released},
		{"excluded 400", httpclienttest.Status(400), []int{429, 503}, 1, false, queue.Deleted},
		{"empty disables statuses", httpclienttest.Status(503), []int{}, 1, false, queue.Deleted},
		{"empty retains connection retries", httpclienttest.FailedConnection(), []int{}, 1, false, queue.Released},
		{"last deleted", httpclienttest.Status(503), nil, 3, false, queue.Deleted},
		{"last failed", httpclienttest.Status(503), nil, 3, true, queue.Failed},
		{"success 299", httpclienttest.Status(299), nil, 1, false, queue.Succeeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := queuedApp(t)
			fake := httpclienttest.New(client).Respond("*", tc.answer)
			events := eventtest.New(client)
			d := prepare(t, webhookserver.From(client.Context()).Call("https://receiver.test").DoNotSign().Configure(func(o *webhookserver.Options) { o.RetryableStatuses = tc.statuses; o.ThrowOnFailure = tc.throw }))
			result := client.Attempt(webhookserver.CallWebhookJob{Delivery: d}, queuetest.Number(tc.number))
			if result.Outcome != tc.want {
				t.Fatalf("outcome %v: %v, want %v", result.Outcome, result.Err, tc.want)
			}
			if tc.want == queue.Released && result.Delay != webhookserver.ExponentialBackoff(tc.number) {
				t.Fatalf("delay %v", result.Delay)
			}
			if tc.want == queue.Deleted || tc.want == queue.Failed {
				events.AssertDispatched[webhookserver.FinalWebhookCallFailedEvent]()
			}
			fake.AssertSentCount(1)
		})
	}
}

func TestRetryAfterJitterAndSyncNeverLoop(t *testing.T) {
	for _, tc := range []struct {
		header string
		delay  time.Duration
	}{
		{"30", 30 * time.Second}, {"3", 10 * time.Second}, {"-1", 10 * time.Second}, {"1.2", 10 * time.Second},
		{"9999999999999999999999", 10 * time.Second}, {"Tue, 01 Jan 2030 00:00:41 GMT", 41 * time.Second},
		{"Tuesday, 01-Jan-30 00:00:42 GMT", 42 * time.Second}, {"Tue Jan  1 00:00:43 2030", 43 * time.Second},
		{"Mon, 31 Dec 2029 23:59:00 GMT", 10 * time.Second},
	} {
		t.Run(tc.header, func(t *testing.T) {
			client := queuedApp(t)
			client.TravelTo(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
			httpclienttest.New(client).Respond("*", httpclienttest.Status(429).WithHeader("Retry-After", tc.header))
			d := prepare(t, webhookserver.From(client.Context()).Call("https://receiver.test").DoNotSign().Configure(func(o *webhookserver.Options) { o.RespectRetryAfter = true }))
			client.Attempt(webhookserver.CallWebhookJob{Delivery: d}).AssertReleasedAfter(tc.delay)
		})
	}
	client := queuedApp(t)
	fake := httpclienttest.New(client).Respond("*", httpclienttest.Status(503).WithHeader("Retry-After", "30"))
	d := prepare(t, webhookserver.From(client.Context()).Call("https://receiver.test").DoNotSign().Configure(func(o *webhookserver.Options) { o.Jitter = true; o.RespectRetryAfter = true }))
	client.Attempt(webhookserver.CallWebhookJob{Delivery: d}).AssertReleasedAfter(30 * time.Second)
	call := webhookserver.From(client.Context()).Call("https://receiver.test").DoNotSign().Configure(func(o *webhookserver.Options) { o.ThrowOnFailure = true; o.Tries = 10 })
	var status *httpclient.StatusError
	if err := call.DispatchSync(client.Context()); !errors.As(err, &status) || status.Response.Status != 503 {
		t.Fatalf("sync error: %v", err)
	}
	fake.AssertSentCount(2)
}

func TestNamedSyncConnectionEndsWithFinalFailure(t *testing.T) {
	cfg := laraveltest.Config()
	cfg.Queue.Connections["immediate"] = config.QueueConnection{Driver: "sync"}
	client := laraveltest.New(t, laravel.Options{Config: cfg, Packages: []laravel.Package{webhookserver.New()}}, laraveltest.Queue("immediate"))
	ctx := client.Context()
	events := eventtest.New(client)
	fake := httpclienttest.New(client).Respond("*", httpclienttest.Status(503))
	_, err := webhookserver.From(ctx).Call("https://receiver.test").DoNotSign().Configure(func(o *webhookserver.Options) {
		o.ThrowOnFailure = true
	}).Dispatch(ctx)
	var status *httpclient.StatusError
	if !errors.As(err, &status) {
		t.Fatalf("expected final HTTP failure on named sync connection, got %v", err)
	}
	fake.AssertSentCount(1)
	events.AssertDispatched[webhookserver.FinalWebhookCallFailedEvent]()
}

type customJob struct{ webhookserver.CallWebhookJob }

func (j customJob) Handle(ctx context.Context) error {
	j.Delivery.Headers.Set("X-Custom-Job", "used")
	return j.CallWebhookJob.Handle(ctx)
}

type urlSigner struct{}

func (urlSigner) HeaderName() string { return "X-Signature" }
func (urlSigner) Sign(destination string, body []byte, secret string) (string, error) {
	return destination + ":" + signature(body), nil
}

func TestConfiguredExtensionsSurviveNativeQueueSerialization(t *testing.T) {
	client := queuedApp(t, func(cfg *webhookserver.Config) {
		cfg.Jobs["custom"] = webhookserver.Job(func(d webhookserver.Delivery) customJob {
			return customJob{CallWebhookJob: webhookserver.CallWebhookJob{Delivery: d}}
		})
		cfg.Job = "custom"
		cfg.Signer = urlSigner{}
		cfg.Serialize = func(any) ([]byte, error) { return []byte("custom\x00\xff"), nil }
		cfg.Backoffs["short"] = func(int) time.Duration { return 17 * time.Second }
		cfg.Backoff = "short"
		cfg.Client = func(_ context.Context, _ webhookserver.Delivery, c *httpclient.Client) (*httpclient.Client, error) {
			return c.Header("X-Custom-Client", "used"), nil
		}
	})
	ctx := client.Context()
	fake := httpclienttest.New(client).Respond("*", httpclienttest.Status(503))
	if _, err := webhookserver.From(ctx).Call("https://receiver.test/").Payload(map[string]int{"a": 1}).Secret("secret").Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	worker, err := queue.From(ctx).Worker("database")
	if err != nil {
		t.Fatal(err)
	}
	job, err := worker.Reserve(ctx, []string{"default"})
	if err != nil || job == nil {
		t.Fatalf("reserve: %v", err)
	}
	if bytes.Contains(job.Payload(), []byte("secret")) {
		t.Fatal("signing secret entered queue")
	}
	processed, err := worker.Process(ctx, job)
	if err != nil || processed.Outcome != queue.Released {
		t.Fatalf("process: %+v, %v", processed, err)
	}
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return bytes.Equal(req.Body, []byte("custom\x00\xff")) && req.HasHeader("X-Custom-Job", "used") && req.HasHeader("X-Custom-Client", "used") && req.HasHeader("X-Signature", "https://receiver.test/:"+signature(req.Body))
	})
	client.Travel(16 * time.Second)
	if next, _ := worker.Reserve(ctx, []string{"default"}); next != nil {
		t.Fatal("custom backoff ignored")
	}
	client.Travel(time.Second)
	if next, _ := worker.Reserve(ctx, []string{"default"}); next == nil {
		t.Fatal("custom backoff not reached")
	}
}

type recordResult struct {
	Event webhookserver.WebhookCallSucceededEvent
}

func (j recordResult) Handle(ctx context.Context) error {
	return db.Table("jobs").Insert(ctx, db.Values{"queue": "recorded", "payload": string(j.Event.Response.Body), "attempts": j.Event.Attempt, "available_at": time.Now(), "created_at": time.Now()})
}

func TestQueuedListenerReceivesBinaryResponseSnapshot(t *testing.T) {
	cfg := laraveltest.Config()
	cfg.Database.URL = "sqlite::memory:"
	client := laraveltest.New(t, laravel.Options{Config: cfg, Packages: []laravel.Package{webhookserver.New()}, Drivers: []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{{Name: "create_jobs", Run: queue.CreateTables}},
		Listeners:  []laravel.Listener{laravel.ListenQueued(func(e webhookserver.WebhookCallSucceededEvent) recordResult { return recordResult{Event: e} })},
	}, laraveltest.RefreshDatabase, laraveltest.Queue("database"))
	ctx := client.Context()
	body := []byte{0, 255, 128, 'O', 'K'}
	httpclienttest.New(client).Respond("*", httpclienttest.Status(200).WithBody(body))
	if err := webhookserver.From(ctx).Call("https://receiver.test").RawBody(body).DoNotSign().DispatchSync(ctx); err != nil {
		t.Fatal(err)
	}
	worker, err := queue.From(ctx).Worker("database")
	if err != nil {
		t.Fatal(err)
	}
	job, err := worker.Reserve(ctx, []string{"default"})
	if err != nil || job == nil {
		t.Fatalf("listener reserve: %v", err)
	}
	result, err := worker.Process(ctx, job)
	if err != nil || result.Outcome != queue.Succeeded {
		t.Fatalf("listener process: %+v %v", result, err)
	}
	client.AssertDatabaseHas("jobs", db.Values{"queue": "recorded", "payload": string(body), "attempts": 1})
}

func TestNetworkRedirectsCancellationAndTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			w.Header().Set("Set-Cookie", "session=bad")
			http.Redirect(w, r, "/end", http.StatusTemporaryRedirect)
		case "/end":
			body, _ := io.ReadAll(r.Body)
			if string(body) != "raw" || r.Header.Get("Cookie") != "" || r.Header.Get("Signature") != signature(body) {
				w.WriteHeader(400)
				return
			}
			w.WriteHeader(204)
		case "/slow":
			_, _ = io.Copy(io.Discard, r.Body)
			<-r.Context().Done()
		}
	}))
	defer server.Close()
	client := app(t)
	ctx := client.Context()
	if err := webhookserver.From(ctx).Call(server.URL + "/redirect").RawBody([]byte("raw")).Secret("secret").Configure(func(o *webhookserver.Options) { o.ThrowOnFailure = true }).DispatchSync(ctx); err != nil {
		t.Fatal(err)
	}
	for _, cancelled := range []bool{false, true} {
		ctx, cancel := context.WithCancel(ctx)
		if cancelled {
			cancel()
		}
		err := webhookserver.From(ctx).Call(server.URL + "/slow").DoNotSign().Configure(func(o *webhookserver.Options) { o.Timeout = 20 * time.Millisecond; o.ThrowOnFailure = true }).DispatchSync(ctx)
		cancel()
		if err == nil {
			t.Fatal("expected request interruption")
		}
	}
}

func TestTLSAndProxyOptions(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	dir := t.TempDir()
	ca := filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	client := app(t)
	ctx := client.Context()
	for _, tc := range []struct {
		name      string
		options   webhookserver.TransportOptions
		wantError bool
	}{
		{"untrusted", webhookserver.TransportOptions{}, true},
		{"trusted CA", webhookserver.TransportOptions{CAFile: ca}, false},
		{"explicit verification opt-out", webhookserver.TransportOptions{InsecureSkipVerify: true}, false},
		{"missing CA", webhookserver.TransportOptions{CAFile: filepath.Join(dir, "missing")}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := webhookserver.From(ctx).Call(server.URL).DoNotSign().Configure(func(o *webhookserver.Options) {
				o.Transport = tc.options
				o.ThrowOnFailure = true
			}).DispatchSync(ctx)
			if (err != nil) != tc.wantError {
				t.Fatalf("TLS request error = %v, want error %v", err, tc.wantError)
			}
		})
	}
	clientKey := server.TLS.Certificates[0].PrivateKey
	template := &x509.Certificate{SerialNumber: big.NewInt(2), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		IsCA: true, BasicConstraintsValid: true}
	clientDER, err := x509.CreateCertificate(rand.Reader, template, template, server.Certificate().PublicKey, clientKey)
	if err != nil {
		t.Fatal(err)
	}
	certificate := filepath.Join(dir, "client.pem")
	if err := os.WriteFile(certificate, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: clientDER}), 0600); err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	clientCert, err := x509.ParseCertificate(clientDER)
	if err != nil {
		t.Fatal(err)
	}
	pool.AddCert(clientCert)
	mutual := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.TLS.PeerCertificates) == 0 {
			t.Error("missing client certificate")
		}
		w.WriteHeader(204)
	}))
	mutual.TLS = &tls.Config{ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool}
	mutual.StartTLS()
	defer mutual.Close()
	key := filepath.Join(dir, "key.pem")
	keyDER, err := x509.MarshalPKCS8PrivateKey(clientKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0600); err != nil {
		t.Fatal(err)
	}
	for _, withCertificate := range []bool{false, true} {
		err := webhookserver.From(ctx).Call(mutual.URL).DoNotSign().Configure(func(o *webhookserver.Options) {
			o.ThrowOnFailure = true
			o.Transport.CAFile = ca
			if withCertificate {
				o.Transport.Certificate = certificate
				o.Transport.PrivateKey = key
			}
		}).DispatchSync(ctx)
		if (err == nil) != withCertificate {
			t.Fatalf("mTLS with certificate %v: %v", withCertificate, err)
		}
	}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host != "unresolvable.invalid" || !r.URL.IsAbs() {
			t.Errorf("unexpected proxy URL: %s", r.URL)
		}
		w.WriteHeader(204)
	}))
	defer proxy.Close()
	for _, perScheme := range []bool{false, true} {
		err := webhookserver.From(ctx).Call("http://unresolvable.invalid/hook").DoNotSign().Configure(func(o *webhookserver.Options) {
			o.ThrowOnFailure = true
			if perScheme {
				o.Transport.Proxies = map[string]string{"http": proxy.URL}
			} else {
				o.Transport.Proxy = proxy.URL
			}
		}).DispatchSync(ctx)
		if err != nil {
			t.Fatal(err)
		}
	}
	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer direct.Close()
	err = webhookserver.From(ctx).Call(direct.URL).DoNotSign().Configure(func(o *webhookserver.Options) {
		o.ThrowOnFailure = true
		o.Transport.Proxy = "http://127.0.0.1:1"
		o.Transport.NoProxy = []string{"127.0.0.1"}
	}).DispatchSync(ctx)
	if err != nil {
		t.Fatalf("proxy exclusion failed: %v", err)
	}
}

func TestEnvironmentOverridesAndPackageReuse(t *testing.T) {
	pkg := webhookserver.New(func(c *webhookserver.Config) { c.Tries = 7 })
	for _, method := range []string{"PUT", "PATCH"} {
		client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(map[string]string{"WEBHOOK_SERVER_HTTP_VERB": method, "WEBHOOK_SERVER_TRIES": "2"}))
		d := prepare(t, webhookserver.From(client.Context()).Call("https://receiver.test").DoNotSign())
		if d.Method != method || d.Tries != 7 {
			t.Fatalf("settings leaked or override lost: %+v", d.Options)
		}
	}
	_, err := laravel.New(laravel.Options{Config: laraveltest.Config(), Env: config.NewEnv(map[string]string{"WEBHOOK_SERVER_TRIES": "many"}), Packages: []laravel.Package{webhookserver.New()}})
	if err == nil || !strings.Contains(err.Error(), "WEBHOOK_SERVER_TRIES") {
		t.Fatalf("invalid environment: %v", err)
	}
}

func ExampleDefaultSigner() {
	signature, _ := (webhookserver.DefaultSigner{}).Sign("https://example.com", []byte(`{"key":"value"}`), "secret")
	fmt.Println(signature)
	// Output: ee2012a00f1649bc35f4cfe1fa582b2ebda5cbf2ef82713d6dc2ec93d81f96fb
}

func TestPreparedSnapshotsDoNotAliasBuilder(t *testing.T) {
	client := app(t)
	call := webhookserver.From(client.Context()).Call("https://receiver.test").DoNotSign()
	first := prepare(t, call)
	first.Headers.Set("Content-Type", "changed")
	second := prepare(t, call)
	if second.Headers.Get("Content-Type") != "application/json" {
		t.Fatal("prepared headers alias builder")
	}
	encoded, err := json.Marshal(webhookserver.CallWebhookJob{Delivery: second})
	if err != nil {
		t.Fatal(err)
	}
	var job webhookserver.CallWebhookJob
	if err := json.Unmarshal(encoded, &job); err != nil || job.Delivery.RetryableStatuses != nil {
		t.Fatalf("nil retry policy lost in queue encoding: %+v, %v", job, err)
	}
}

func TestHeadersCanBeAddedAfterClearingDefaults(t *testing.T) {
	client := app(t, func(cfg *webhookserver.Config) { cfg.Headers = nil })
	call := webhookserver.From(client.Context()).Call("https://receiver.test").
		Header("X-Custom", "value").DoNotSign()
	delivery := prepare(t, call)
	if delivery.Headers.Get("X-Custom") != "value" || delivery.Headers.Get("Content-Type") != "" {
		t.Fatalf("headers = %v", delivery.Headers)
	}
}
