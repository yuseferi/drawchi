package workspace

import (
	"fmt"
	"github.com/yuseferi/drawvault/internal/provider"
	"testing"
)

func TestResultCodes(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code string
	}{{provider.ErrAuthRequired, "auth_required"}, {provider.ErrNotFound, "not_found"}, {provider.ErrForbidden, "forbidden"}, {provider.ErrRateLimited, "rate_limited"}, {provider.ErrNetwork, "network"}, {provider.ErrInvalidInput, "invalid_input"}} {
		r := ResultFrom("ignored", fmt.Errorf("wrapped: %w", tc.err))
		if r.OK || r.Data != nil || r.Code != tc.code || r.Error == "" {
			t.Fatal(r)
		}
	}
	r := ResultFrom("value", nil)
	if !r.OK || r.Code != "" || r.Error != "" || r.Data != "value" {
		t.Fatal(r)
	}
}
