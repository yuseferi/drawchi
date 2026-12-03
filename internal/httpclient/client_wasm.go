//go:build js && wasm

package httpclient

import (
	"context"
	"fmt"
	"sync"
	"syscall/js"
)

type fetchClient struct{}

// New returns the browser fetch client.
func New() Client { return fetchClient{} }

// NewWithHTTP exists so host-oriented tests still compile for js/wasm vet.
func NewWithHTTP(_ any) Client { return fetchClient{} }

func (fetchClient) Do(ctx context.Context, req *Request) (*Response, error) {
	opts := js.Global().Get("Object").New()
	opts.Set("method", req.Method)
	headers := js.Global().Get("Headers").New()
	for key, values := range req.Header {
		for _, value := range values {
			headers.Call("append", key, value)
		}
	}
	opts.Set("headers", headers)
	if req.Body != nil {
		body := js.Global().Get("Uint8Array").New(len(req.Body))
		js.CopyBytesToJS(body, req.Body)
		opts.Set("body", body)
	}
	controller := js.Global().Get("AbortController").New()
	opts.Set("signal", controller.Get("signal"))
	stop := context.AfterFunc(ctx, func() { controller.Call("abort") })
	defer stop()

	resp, err := await(ctx, js.Global().Call("fetch", req.URL, opts))
	if err != nil {
		return nil, err
	}
	status := resp.Get("status").Int()
	header := Header{}
	forEach := js.FuncOf(func(_ js.Value, args []js.Value) any {
		header.Add(args[1].String(), args[0].String())
		return nil
	})
	resp.Get("headers").Call("forEach", forEach)
	forEach.Release()
	buffer, err := await(ctx, resp.Call("arrayBuffer"))
	if err != nil {
		return nil, err
	}
	bytes := js.Global().Get("Uint8Array").New(buffer)
	data := make([]byte, bytes.Length())
	js.CopyBytesToGo(data, bytes)
	return &Response{StatusCode: status, Header: header, Body: data}, nil
}

type fetchResult struct {
	value js.Value
	err   error
}

func await(ctx context.Context, promise js.Value) (js.Value, error) {
	ch := make(chan fetchResult, 2)
	var then, catch js.Func
	var once sync.Once
	release := func() {
		once.Do(func() {
			then.Release()
			catch.Release()
		})
	}
	then = js.FuncOf(func(_ js.Value, args []js.Value) any {
		ch <- fetchResult{value: args[0]}
		release()
		return nil
	})
	catch = js.FuncOf(func(_ js.Value, args []js.Value) any {
		ch <- fetchResult{err: fmt.Errorf("fetch: %s", jsErrorMessage(args[0]))}
		release()
		return nil
	})
	promise.Call("then", then).Call("catch", catch)
	select {
	case result := <-ch:
		release()
		return result.value, result.err
	case <-ctx.Done():
		return js.Undefined(), ctx.Err()
	}
}

func jsErrorMessage(v js.Value) string {
	if v.Type() == js.TypeObject {
		if msg := v.Get("message"); msg.Type() == js.TypeString {
			return msg.String()
		}
	}
	return v.String()
}
