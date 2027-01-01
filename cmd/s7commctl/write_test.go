// SPDX-License-Identifier: MIT

package s7commctl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/otfabric/go-s7comm/client"
)

// An interrupt between two requests of one value: the library has no word for that.
func TestInterruptedWriteText(t *testing.T) {
	for _, test := range []struct {
		err  error
		one  bool
		want string
	}{
		{context.Canceled, true, "write failed: context canceled; nothing was written"},
		{context.Canceled, false, "write failed: context canceled; the value needs more than one request, and a part of it can be written: read it back"},
		{fmt.Errorf("%w: %w", context.Canceled, client.ErrOutcomeUnknown), true, "write failed: context canceled: " + client.ErrOutcomeUnknown.Error()},
		{context.DeadlineExceeded, false, "write failed: context deadline exceeded"},
	} {
		before := ExitRuntime(fmt.Errorf("write failed: %w", test.err))
		if got := interruptedWrite(before, test.one); got.Error() != test.want || exitCode(got) != exitCode(before) || !errors.Is(got, test.err) {
			t.Errorf("%d, %v; want %q", exitCode(got), got, test.want)
		}
	}
}

func TestConfirmWrite(t *testing.T) {
	if !confirmWrite(strings.NewReader("yes\n"), io.Discard, "") {
		t.Fatal("expected yes confirmation")
	}
	if confirmWrite(strings.NewReader("no\n"), io.Discard, "") {
		t.Fatal("expected no confirmation to fail")
	}
}
