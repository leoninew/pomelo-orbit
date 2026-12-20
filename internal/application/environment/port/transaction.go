package port

import "context"

// TransactionRunner executes multi-step Environment writes inside a single
// short database transaction.
type TransactionRunner interface {
	RunInTransaction(ctx context.Context, fn func(context.Context) error) error
}
