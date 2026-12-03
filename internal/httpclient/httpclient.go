// Package httpclient is a small HTTP abstraction with a net/http implementation
// for host builds and a browser fetch implementation for js/wasm. Keeping
// net/http out of the Wasm build removes its transport, HTTP/2 and TLS code
// from the download.
package httpclient

import (
	"context"
	"strings"
)

const (
	MethodGet    = "GET"
	MethodPost   = "POST"
	MethodPut    = "PUT"
	MethodPatch  = "PATCH"
	MethodDelete = "DELETE"
)

const (
	StatusOK                  = 200
	StatusCreated             = 201
	StatusUnauthorized        = 401
	StatusForbidden           = 403
	StatusNotFound            = 404
	StatusConflict            = 409
	StatusUnprocessableEntity = 422
	StatusTooManyRequests     = 429
)

// Header is a case-insensitive HTTP header map.
type Header map[string][]string

func (h Header) Set(key, value string) {
	for k := range h {
		if strings.EqualFold(k, key) {
			delete(h, k)
		}
	}
	h[key] = []string{value}
}
func (h Header) Add(key, value string) {
	for k := range h {
		if strings.EqualFold(k, key) {
			h[k] = append(h[k], value)
			return
		}
	}
	h[key] = []string{value}
}
func (h Header) Get(key string) string {
	if values := h.Values(key); len(values) > 0 {
		return values[0]
	}
	return ""
}
func (h Header) Values(key string) []string {
	var out []string
	for k, values := range h {
		if strings.EqualFold(k, key) {
			out = append(out, values...)
		}
	}
	return out
}

// Request is a provider-neutral HTTP request.
type Request struct {
	Method string
	URL    string
	Header Header
	Body   []byte
}

// Response is a provider-neutral HTTP response with the body fully read.
type Response struct {
	StatusCode int
	Header     Header
	Body       []byte
}

// Client performs HTTP requests.
type Client interface {
	Do(ctx context.Context, req *Request) (*Response, error)
}
