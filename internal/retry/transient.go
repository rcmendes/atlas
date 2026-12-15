package retry

import (
	"errors"
	"io"
	"net"
	"syscall"
)

// TransientIO marks err as a Retryable failure when it is, or wraps, a transient IO or network error:
// EIO, EAGAIN, EBUSY, ETIMEDOUT, ECONNRESET, ECONNREFUSED, EPIPE, io.ErrUnexpectedEOF or a net.Error that
// reports a timeout. The checks are typed (errors.Is and errors.As), never on message text. Any other
// error, a permanent one such as ENOENT, EACCES or ENOSPC, is returned unchanged, as is nil and an error
// that is already Retryable.
func TransientIO(err error) error {
	if err == nil || IsRetryable(err) {
		return err
	}
	for _, errno := range []syscall.Errno{syscall.EIO, syscall.EAGAIN, syscall.EBUSY, syscall.ETIMEDOUT,
		syscall.ECONNRESET, syscall.ECONNREFUSED, syscall.EPIPE} {
		if errors.Is(err, errno) {
			return Retryable(err)
		}
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return Retryable(err)
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return Retryable(err)
	}
	return err
}
