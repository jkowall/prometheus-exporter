package collector

import (
	"errors"
	"testing"
)

// TestStacksClassify pins how the stacks collector reads the answers a
// machine-user API key gets for the root stacks field: unsupported on releases
// that refuse it and on releases whose schema hides it, while a field missing
// beneath it stays a failure.
func TestStacksClassify(t *testing.T) {
	const (
		hiddenRoot   = `Cannot query field "stacks" on type "Query".`
		missingChild = `Cannot query field "stateSetAt" on type "Stack".`
	)

	for _, test := range []struct {
		name        string
		err         error
		unsupported bool
	}{
		{name: "machine session refused", err: apiErrors("not available for machine sessions"), unsupported: true},
		{name: "root field hidden from the schema", err: apiErrors(hiddenRoot), unsupported: true},
		{name: "field beneath the root missing", err: apiErrors(missingChild)},
		{name: "root hidden beside a missing child", err: apiErrors(hiddenRoot, missingChild)},
		{name: "genuine failure", err: apiErrors("internal error")},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := errors.Is(classify(NewStacks(), test.err), ErrNotSupported); got != test.unsupported {
				t.Fatalf("unsupported = %v, want %v", got, test.unsupported)
			}
		})
	}
}
