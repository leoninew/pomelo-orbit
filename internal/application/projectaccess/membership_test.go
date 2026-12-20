package projectaccess

import (
	"context"
	"errors"
	"testing"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type stubReader struct {
	project    model.Project
	projectErr error
	member     bool
	memberErr  error
	gotProject string
}

func (r *stubReader) Project(_ context.Context, id string) (model.Project, error) {
	r.gotProject = id
	return r.project, r.projectErr
}

func (r *stubReader) IsProjectMember(_ context.Context, _ string, _ string) (bool, error) {
	return r.member, r.memberErr
}

func TestLoadForMemberAndEnsureMember(t *testing.T) {
	ctx := context.Background()

	if err := EnsureMember(ctx, nil, "proj-1", "user-1"); !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("nil reader error = %v, want KindInternal", err)
	}
	if err := EnsureMember(ctx, &stubReader{}, "   ", "user-1"); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("empty projectId error = %v, want KindValidation", err)
	}
	if err := EnsureMember(ctx, &stubReader{projectErr: repository.ErrNotFound}, "proj-missing", "user-1"); !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("missing project error = %v, want KindNotFound", err)
	}
	if err := EnsureMember(ctx, &stubReader{projectErr: errors.New("db down")}, "proj-1", "user-1"); !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("load failure error = %v, want KindInternal", err)
	}
	if err := EnsureMember(ctx, &stubReader{memberErr: errors.New("db down")}, "proj-1", "user-1"); !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("membership failure error = %v, want KindInternal", err)
	}
	if err := EnsureMember(ctx, &stubReader{member: false}, "proj-1", "user-1"); !apperror.IsKind(err, apperror.KindForbidden) {
		t.Fatalf("non-member error = %v, want KindForbidden", err)
	}

	reader := &stubReader{project: model.Project{Id: "proj-1", Name: "Demo"}, member: true}
	got, err := LoadForMember(ctx, reader, "  proj-1  ", "user-1")
	if err != nil {
		t.Fatalf("LoadForMember() error = %v", err)
	}
	if got.Id != "proj-1" || reader.gotProject != "proj-1" {
		t.Fatalf("got=%+v, queried projectId=%q", got, reader.gotProject)
	}
}
