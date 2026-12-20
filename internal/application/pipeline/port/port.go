package pipelineport

import "context"

// TransactionRunner executes multi-step Pipeline writes and lock-guarded
// checks inside a single short database transaction.
type TransactionRunner interface {
	RunInTransaction(ctx context.Context, fn func(context.Context) error) error
}
