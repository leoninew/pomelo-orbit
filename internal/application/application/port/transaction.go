package applicationport

import "context"

// TransactionRunner executes multi-step Application writes inside a single
// short database transaction.
type TransactionRunner interface {
	RunInTransaction(ctx context.Context, fn func(context.Context) error) error
}
