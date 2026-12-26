package dispatcher

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// maxErrorBodyBytes bounds how much of an error response is read and logged.
const maxErrorBodyBytes = 64 << 10

// StatusError is returned by HTTPDispatcher.Send when the backend answered with
// a non-success status code.
type StatusError struct {
	StatusCode int
	Status     string

	// Err is set when the response body could not be read.
	Err error
}

func (e *StatusError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%d %s - %s", e.StatusCode, e.Status, e.Err)
	}
	return fmt.Sprintf("%d %s", e.StatusCode, e.Status)
}

func (e *StatusError) Unwrap() error { return e.Err }

// Retryable reports whether sending the same request again may succeed.
func (e *StatusError) Retryable() bool {
	return e.StatusCode == http.StatusRequestTimeout ||
		e.StatusCode == http.StatusTooManyRequests ||
		e.StatusCode >= 500
}

// HTTPDispatcher implements the Dispatcher interface using HTTP transport.
type HTTPDispatcher struct {
	config Config
	client http.Client

	// The write key is kept behind a function, and left out of config, so that
	// it isn't printed either when a struct that holds the dispatcher is
	// formatted, see Format.
	writeKey func() string
}

// HTTPOption is a function that configures an HTTPDispatcher.
type HTTPOption func(*HTTPDispatcher)

// WithTransport sets a custom HTTP transport for the dispatcher.
func WithTransport(transport http.RoundTripper) HTTPOption {
	return func(d *HTTPDispatcher) {
		d.client.Transport = transport
		if supportsTimeout(transport) {
			d.client.Timeout = 10 * time.Second
		}
	}
}

// WithTimeout sets the HTTP client timeout.
func WithTimeout(timeout time.Duration) HTTPOption {
	return func(d *HTTPDispatcher) {
		d.client.Timeout = timeout
	}
}

// NewHTTPDispatcher creates a new HTTP dispatcher with the given configuration.
func NewHTTPDispatcher(config Config, opts ...HTTPOption) *HTTPDispatcher {
	writeKey := config.WriteKey
	config.WriteKey = ""
	config.Endpoint = strings.TrimRight(config.Endpoint, "/")

	d := &HTTPDispatcher{
		config:   config,
		writeKey: func() string { return writeKey },
		client: http.Client{
			Transport: http.DefaultTransport,
			Timeout:   10 * time.Second,
			// A redirected POST can lose its body and still end in a 200, so a
			// redirect is reported as a failure instead of being followed.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}

	for _, opt := range opts {
		opt(d)
	}

	return d
}

// Format implements fmt.Formatter: whatever the verb, the write key and the HTTP
// connections, which hold it too, are not printed.
func (d HTTPDispatcher) Format(f fmt.State, _ rune) {
	io.WriteString(f, "origamy.HTTPDispatcher{writeKey: REDACTED}")
}

// Send implements the Dispatcher interface by sending the payload via HTTP POST.
func (d *HTTPDispatcher) Send(payload []byte) error {
	url := d.config.Endpoint + "/v1/batch"
	req, err := http.NewRequest("POST", url, bytes.NewReader(payload))
	if err != nil {
		d.errorf("creating request - %s", err)
		return err
	}

	version := d.config.Version
	if version == "" {
		version = "3.0.0"
	}
	req.Header.Add("User-Agent", "origamy-go (version: "+version+")")
	req.Header.Add("Content-Type", "application/json")
	req.Header.Add("Content-Length", strconv.Itoa(len(payload)))
	req.SetBasicAuth(d.writeKey(), "")

	res, err := d.client.Do(req)
	if err != nil {
		d.errorf("sending request - %s", err)
		return err
	}
	defer res.Body.Close()

	return d.handleResponse(res)
}

// Close implements the Dispatcher interface. HTTP dispatcher doesn't require cleanup.
func (d *HTTPDispatcher) Close() error {
	return nil
}

// handleResponse processes the HTTP response and returns an error for non-success status codes.
func (d *HTTPDispatcher) handleResponse(res *http.Response) error {
	if res.StatusCode < 300 {
		d.debugf("response %s", res.Status)
		return nil
	}

	body, err := io.ReadAll(io.LimitReader(res.Body, maxErrorBodyBytes))
	if err != nil {
		d.errorf("response %d %s - %s", res.StatusCode, res.Status, err)
		return &StatusError{StatusCode: res.StatusCode, Status: res.Status, Err: err}
	}

	d.logf("response %d %s – %s", res.StatusCode, res.Status, string(body))
	return &StatusError{StatusCode: res.StatusCode, Status: res.Status}
}

func (d *HTTPDispatcher) debugf(format string, args ...interface{}) {
	if d.config.Verbose && d.config.Logger != nil {
		d.config.Logger.Logf(format, args...)
	}
}

func (d *HTTPDispatcher) logf(format string, args ...interface{}) {
	if d.config.Logger != nil {
		d.config.Logger.Logf(format, args...)
	}
}

func (d *HTTPDispatcher) errorf(format string, args ...interface{}) {
	if d.config.Logger != nil {
		d.config.Logger.Errorf(format, args...)
	}
}
