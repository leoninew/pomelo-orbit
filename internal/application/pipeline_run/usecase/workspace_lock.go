package pipelinerunsvc

import (
	"context"
	"sync"
)

type workspaceLocker struct {
	locks sync.Map
}

func newWorkspaceLocker() *workspaceLocker {
	return &workspaceLocker{}
}

func workspaceLockKey(environmentId, repositoryCode string) string {
	return environmentId + "\x00" + repositoryCode
}

func (l *workspaceLocker) Lock(ctx context.Context, key string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	value, _ := l.locks.LoadOrStore(key, make(chan struct{}, 1))
	gate := value.(chan struct{})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case gate <- struct{}{}:
		if err := ctx.Err(); err != nil {
			<-gate
			return nil, err
		}
		return func() { <-gate }, nil
	}
}
