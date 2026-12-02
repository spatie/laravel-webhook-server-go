package webhookserver

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"

	"go.laravel.com/httpclient"
)

// TransportOptions are file paths and policy, not private key bytes. Paths must exist on workers.
// Load encrypted keys yourself and install them through Config.Client instead.
type TransportOptions struct {
	Proxy              string
	Proxies            map[string]string
	NoProxy            []string
	Certificate        string
	PrivateKey         string
	CAFile             string
	InsecureSkipVerify bool
}

func (o TransportOptions) apply(client *httpclient.Client) (*httpclient.Client, error) {
	if o.Proxy == "" && len(o.Proxies) == 0 && o.Certificate == "" && o.PrivateKey == "" && o.CAFile == "" && !o.InsecureSkipVerify {
		return client, nil
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: o.InsecureSkipVerify} // Explicit per-call opt-out, never the default.
	if o.Certificate != "" || o.PrivateKey != "" {
		cert, err := tls.LoadX509KeyPair(o.Certificate, o.PrivateKey)
		if err != nil {
			return nil, fmt.Errorf("webhookserver: client certificate: %w", err)
		}
		transport.TLSClientConfig.Certificates = []tls.Certificate{cert}
	}
	if o.CAFile != "" {
		pem, err := os.ReadFile(o.CAFile)
		if err != nil {
			return nil, err
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("webhookserver: CA file contains no certificates")
		}
		transport.TLSClientConfig.RootCAs = pool
	}
	if o.Proxy != "" || len(o.Proxies) > 0 {
		transport.Proxy = func(req *http.Request) (*url.URL, error) {
			for _, host := range o.NoProxy {
				if req.URL.Hostname() == host || strings.HasPrefix(host, ".") && strings.HasSuffix(req.URL.Hostname(), host) {
					return nil, nil
				}
			}
			proxy := o.Proxy
			if selected, ok := o.Proxies[req.URL.Scheme]; ok {
				proxy = selected
			}
			if proxy == "" {
				return nil, nil
			}
			return url.Parse(proxy)
		}
	}
	// Per-call transports cannot share their pool with the application's client.
	transport.DisableKeepAlives = true
	return client.Transport(transport), nil
}

func validateRequest(d Delivery) error {
	_, err := http.NewRequest(d.Method, d.URL, nil)
	if err != nil {
		return err
	}
	headers := d.Headers.Clone()
	if d.UseTimestamp {
		headers.Set(d.TimestampHeader, "0")
	}
	for name, values := range headers {
		if name == "" || strings.IndexFunc(name, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", r))
		}) >= 0 {
			return fmt.Errorf("webhookserver: invalid header name %q", name)
		}
		for _, value := range values {
			if strings.IndexFunc(value, func(r rune) bool { return r == 127 || r < 32 && r != '\t' }) >= 0 {
				return fmt.Errorf("webhookserver: invalid header value for %q", name)
			}
		}
	}
	return nil
}
