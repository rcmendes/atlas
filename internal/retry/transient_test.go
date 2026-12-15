package retry_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"syscall"
	"testing"

	"github.com/rcmendes/atlas/internal/retry"
)

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return false }

type noTimeoutErr struct{}

func (noTimeoutErr) Error() string { return "not a timeout" }
func (noTimeoutErr) Timeout() bool { return false }

func TestTransientIOMarksTransientIOErrorsRetryable(t *testing.T) {
	var _ net.Error = timeoutErr{}
	cases := map[string]error{
		"EIO":             &os.PathError{Op: "read", Path: "/x", Err: syscall.EIO},
		"EAGAIN":          syscall.EAGAIN,
		"EBUSY":           fmt.Errorf("open: %w", syscall.EBUSY),
		"ETIMEDOUT":       syscall.ETIMEDOUT,
		"ECONNRESET":      &net.OpError{Op: "read", Err: syscall.ECONNRESET},
		"ECONNREFUSED":    syscall.ECONNREFUSED,
		"EPIPE":           syscall.EPIPE,
		"unexpected EOF":  fmt.Errorf("read: %w", io.ErrUnexpectedEOF),
		"network timeout": fmt.Errorf("gh: %w", timeoutErr{}),
	}
	for name, err := range cases {
		t.Run(name, func(t *testing.T) {
			got := retry.TransientIO(err)
			if !retry.IsRetryable(got) {
				t.Errorf("TransientIO(%v) is not Retryable", err)
			}
			if !errors.Is(got, err) {
				t.Errorf("TransientIO(%v) lost the original error", err)
			}
		})
	}
}

func TestTransientIOLeavesPermanentErrorsAlone(t *testing.T) {
	cases := map[string]error{
		"ENOENT":        &fs.PathError{Op: "open", Path: "/x", Err: syscall.ENOENT},
		"EACCES":        &os.PathError{Op: "open", Path: "/x", Err: syscall.EACCES},
		"ENOSPC":        syscall.ENOSPC,
		"plain":         errors.New("parse error at line 3"),
		"not timeout":   noTimeoutErr{},
		"canceled":      context.Canceled,
		"missing clone": os.ErrNotExist,
	}
	for name, err := range cases {
		t.Run(name, func(t *testing.T) {
			if got := retry.TransientIO(err); retry.IsRetryable(got) || got != err {
				t.Errorf("TransientIO(%v) = %v, want the error unchanged and not Retryable", err, got)
			}
		})
	}
}

func TestTransientIOKeepsNilAndAlreadyRetryableErrors(t *testing.T) {
	if retry.TransientIO(nil) != nil {
		t.Error("TransientIO(nil) != nil")
	}
	r := retry.RetryableAfter(errors.New("x"), 5)
	if got := retry.TransientIO(r); got != r {
		t.Error("an already Retryable error must be returned as it is, keeping its delay")
	}
}
