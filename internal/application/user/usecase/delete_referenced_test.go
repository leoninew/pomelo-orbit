package usersvc

import (
	"testing"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestMapWriteErrorMapsErrReferencedToConflict(t *testing.T) {
	err := mapWriteError(repository.ErrReferenced, "user-1")
	if !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("mapWriteError(ErrReferenced) = %v, want KindConflict", err)
	}
}
