package workspace

import "github.com/yuseferi/drawvault/internal/provider"

// Result is the JSON envelope used by the Wasm bridge.
type Result struct {
	OK    bool   `json:"ok"`
	Data  any    `json:"data"`
	Error string `json:"error"`
	Code  string `json:"code"`
}

func ResultFrom(data any, err error) Result {
	if err != nil {
		return Result{Error: err.Error(), Code: provider.Code(err)}
	}
	return Result{OK: true, Data: data}
}
