package ista

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	schemeHTTP          = "http"
	schemeHTTPS         = "https"
	maxIdleConns        = 10
	idleConnTimeout     = 90 * time.Second
	tlsHandshakeTimeout = 10 * time.Second
)

// Method is the HTTP method of a Request.
type Method string

// The methods the client uses.
const (
	// MethodGet is GET.
	MethodGet Method = http.MethodGet
	// MethodPost is POST.
	MethodPost Method = http.MethodPost
)

// Header is one HTTP header.
type Header struct {
	Name  string
	Value string
}

// FormField is one name and value pair of a url-encoded form.
type FormField struct {
	Name  string
	Value string
}

// Request is a single request handed to a Transport.
type Request struct {
	// Method is the HTTP method.
	Method Method
	// URL is the absolute request URL.
	URL string
	// Headers are the request headers in order, including Cookie and Content-Type when
	// applicable.
	Headers []Header
	// Body is the request body: a url-encoded form or a JSON document.
	Body string
}

// String shows the method, the URL, the header names and the body length only, because headers
// and body can carry credentials, cookies and tokens.
func (r *Request) String() string {
	names := make([]string, 0, len(r.Headers))
	for _, header := range r.Headers {
		names = append(names, header.Name)
	}

	return fmt.Sprintf("ista.Request{%s %s headers: [%s] body: %d bytes}",
		r.Method, r.URL, strings.Join(names, " "), len(r.Body))
}

// GoString is the same as String.
func (r *Request) GoString() string {
	return r.String()
}

// Header returns the first header value with the given name (case insensitive), or "".
func (r *Request) Header(name string) string {
	for _, header := range r.Headers {
		if strings.EqualFold(header.Name, name) {
			return header.Value
		}
	}

	return ""
}

// FormFields decodes a url-encoded form body into name and value pairs in order.
func (r *Request) FormFields() []FormField {
	if r.Body == "" {
		return nil
	}

	var fields []FormField

	for _, pair := range strings.Split(r.Body, "&") {
		rawName, rawValue, _ := strings.Cut(pair, "=")

		name, errName := url.QueryUnescape(rawName)
		value, errValue := url.QueryUnescape(rawValue)

		if errName != nil || errValue != nil {
			return nil
		}

		fields = append(fields, FormField{Name: name, Value: value})
	}

	return fields
}

// JSONBody decodes a JSON object body, or returns false when there is none or it is not a JSON
// object.
func (r *Request) JSONBody() (map[string]any, bool) {
	var body map[string]any
	if err := json.Unmarshal([]byte(r.Body), &body); err != nil || body == nil {
		return nil, false
	}

	return body, true
}

// Response is a response returned by a Transport.
type Response struct {
	// Status is the HTTP status code.
	Status int
	// Headers are the response headers; repeated headers appear multiple times.
	Headers []Header
	// Body is the response body decoded as UTF-8.
	Body string
}

// NewResponse creates a response with the given status and body and no headers.
func NewResponse(status int, body string) *Response {
	return &Response{Status: status, Body: body}
}

// WithHeader adds a header and returns the response.
func (r *Response) WithHeader(name, value string) *Response {
	r.Headers = append(r.Headers, Header{Name: name, Value: value})

	return r
}

// String shows the status, the header names and the body length only, because headers and body
// can carry cookies and tokens.
func (r *Response) String() string {
	names := make([]string, 0, len(r.Headers))
	for _, header := range r.Headers {
		names = append(names, header.Name)
	}

	return fmt.Sprintf("ista.Response{%d headers: [%s] body: %d bytes}",
		r.Status, strings.Join(names, " "), len(r.Body))
}

// GoString is the same as String.
func (r *Response) GoString() string {
	return r.String()
}

// Header returns the first header value with the given name (case insensitive), or "".
func (r *Response) Header(name string) string {
	for _, header := range r.Headers {
		if strings.EqualFold(header.Name, name) {
			return header.Value
		}
	}

	return ""
}

// HeaderAll returns all header values with the given name (case insensitive).
func (r *Response) HeaderAll(name string) []string {
	var values []string

	for _, header := range r.Headers {
		if strings.EqualFold(header.Name, name) {
			values = append(values, header.Value)
		}
	}

	return values
}

// Transport performs a single HTTP request without following redirects or managing cookies.
//
// The client handles redirects, retries and the per-host cookie jar itself, so implementations
// must return 3xx responses as they are and must not keep cookies. A failure to obtain any
// response (connection, timeout, TLS) is returned as an error.
type Transport interface {
	// Do sends the request.
	Do(ctx context.Context, req *Request) (*Response, error)
}

// HTTPTransport is the default Transport backed by net/http, without redirects and without a
// cookie jar (the client keeps the cookies per host).
type HTTPTransport struct {
	client  *http.Client
	timeout time.Duration
}

// NewHTTPTransport creates a transport with a request timeout and an optional proxy (http,
// https or socks5).
func NewHTTPTransport(timeout time.Duration, proxyURL string) (*HTTPTransport, error) {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          maxIdleConns,
		IdleConnTimeout:       idleConnTimeout,
		TLSHandshakeTimeout:   tlsHandshakeTimeout,
		ExpectContinueTimeout: time.Second,
	}

	if proxyURL != "" {
		parsed, err := url.Parse(proxyURL)
		if err != nil || parsed.Hostname() == "" {
			return nil, configError("Invalid proxy: proxyUrl must be a valid URL with a scheme and host")
		}

		switch parsed.Scheme {
		case schemeHTTP, schemeHTTPS, "socks5", "socks5h":
			transport.Proxy = http.ProxyURL(parsed)
		default:
			return nil, configError("Invalid proxy: unsupported scheme " + parsed.Scheme)
		}
	}

	return &HTTPTransport{
		client: &http.Client{
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		timeout: timeout,
	}, nil
}

// String describes the transport without its proxy URL.
func (t *HTTPTransport) String() string {
	return "ista.HTTPTransport{timeout: " + t.timeout.String() + "}"
}

// Do sends the request.
func (t *HTTPTransport) Do(ctx context.Context, req *Request) (*Response, error) {
	ctx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()

	var body io.Reader
	if req.Body != "" {
		body = strings.NewReader(req.Body)
	}

	httpRequest, err := http.NewRequestWithContext(ctx, string(req.Method), req.URL, body)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}

	for _, header := range req.Headers {
		httpRequest.Header.Add(header.Name, header.Value)
	}

	httpResponse, err := t.client.Do(httpRequest)
	if err != nil {
		return nil, fmt.Errorf("sending request: %w", err)
	}

	defer func() { _ = httpResponse.Body.Close() }()

	payload, err := io.ReadAll(httpResponse.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	response := &Response{
		Status: httpResponse.StatusCode,
		Body:   strings.ToValidUTF8(string(payload), "�"),
	}

	names := make([]string, 0, len(httpResponse.Header))
	for name := range httpResponse.Header {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		for _, value := range httpResponse.Header[name] {
			response.Headers = append(response.Headers, Header{Name: name, Value: value})
		}
	}

	return response, nil
}
