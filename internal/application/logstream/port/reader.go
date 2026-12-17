package port

import (
	"context"
	"errors"
)

// ErrLogTruncated signals that the backing log file shrank below the requested offset.
var ErrLogTruncated = errors.New("log file was truncated")

// Reader keeps a source connection, but must not retain file handles that block appends.
type Reader interface {
	Read(ctx context.Context, offset int64, limit int) (data []byte, exists bool, err error)
	Close() error
}
