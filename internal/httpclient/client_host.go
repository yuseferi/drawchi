//go:build !js || !wasm

package httpclient

import (
	"bytes"
	"context"
	"io"
	"net/http"
)

type httpClient struct {
	hc *http.Client
}

// New returns the default host HTTP client.
func New() Client {
	return httpClient{hc: http.DefaultClient}
}

// NewWithHTTP wraps a caller-supplied *http.Client (used by tests).
func NewWithHTTP(hc *http.Client) Client {
	if hc == nil {
		hc = http.DefaultClient
	}
	return httpClient{hc: hc}
}

func (c httpClient) Do(ctx context.Context, req *Request) (*Response, error) {
	var body io.Reader
	if req.Body != nil {
		body = bytes.NewReader(req.Body)
	}
	httpReq, err := http.NewRequestWithContext(ctx, req.Method, req.URL, body)
	if err != nil {
		return nil, err
	}
	for key, values := range req.Header {
		for _, value := range values {
			httpReq.Header.Add(key, value)
		}
	}
	resp, err := c.hc.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return &Response{StatusCode: resp.StatusCode, Header: Header(resp.Header), Body: data}, nil
}
