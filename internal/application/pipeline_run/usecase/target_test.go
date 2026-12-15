package pipelinerunsvc

import (
	"context"
	"strings"
	"testing"
	"time"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	environmentsvc "github.com/leoninew/pomelo-orbit/internal/application/environment/usecase"
	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type runTargetEnvironmentStore struct {
	repository.EnvironmentStore
	target environmentport.Target
}

func (store *runTargetEnvironmentStore) EnvironmentByProject(context.Context, string) (model.Environment, error) {
	return store.target.Environment, nil
}

func (store *runTargetEnvironmentStore) EnvironmentNodeAccess(context.Context, string, string) (model.EnvironmentNodeAccess, error) {
	return model.EnvironmentNodeAccess{
		EnvironmentId: store.target.Environment.Id,
		NodeId:        "node-a",
		AccessId:      store.target.Access.Id,
	}, nil
}

func (store *runTargetEnvironmentStore) EnvironmentAccess(context.Context, string) (model.EnvironmentAccess, error) {
	return store.target.Access, nil
}

type runTargetPipelineStore struct {
	directTriggerPipelineStore
	snapshot model.PipelineSnapshot
}

func (store *runTargetPipelineStore) LatestPipelineSnapshot(context.Context, string, string) (model.PipelineSnapshot, error) {
	store.snapshotRequested = true
	return store.snapshot, nil
}

func (store *runTargetPipelineStore) PipelineSnapshot(context.Context, string, string) (model.PipelineSnapshot, error) {
	return store.snapshot, nil
}

func (store *directTriggerPipelineRunStore) PipelineRunVersionBinding(context.Context, string, string) (model.PipelineRunVersionBinding, error) {
	return model.PipelineRunVersionBinding{}, repository.ErrNotFound
}

func readyLocalTarget() environmentport.Target {
	revision := int64(1)
	probeStatus := model.EnvironmentProbeStatusSucceeded
	nodeId := "node-a"
	return environmentport.Target{
		Environment: model.Environment{
			Id: "env-1", ProjectId: "project-1", Platform: model.EnvironmentPlatformLinux,
			WorkspaceRoot: "/srv/orbit", TargetRevision: revision,
		},
		Access: model.EnvironmentAccess{
			Id: "access-local", EnvironmentId: "env-1", Name: "local",
			TargetType: model.EnvironmentTargetTypeLocal, LocalNodeId: &nodeId,
			Revision: revision, LastProbeRevision: &revision, LastProbeStatus: &probeStatus,
		},
	}
}

func readySSHTarget() environmentport.Target {
	revision := int64(1)
	probeStatus := model.EnvironmentProbeStatusSucceeded
	return environmentport.Target{
		Environment: model.Environment{
			Id: "env-1", ProjectId: "project-1", Platform: model.EnvironmentPlatformWindows,
			WorkspaceRoot: "/srv/orbit", TargetRevision: revision,
		},
		Access: model.EnvironmentAccess{
			Id: "access-ssh", EnvironmentId: "env-1", Name: "ssh-primary",
			TargetType: model.EnvironmentTargetTypeSSH,
			Revision:   revision, LastProbeRevision: &revision, LastProbeStatus: &probeStatus,
			SSH: &model.EnvironmentSSHTarget{
				Host: "example.test", Port: 22, Username: "orbit",
				CredentialId: "credential-1", CredentialRevision: 1,
				HostKeyFingerprint: "SHA256:abcdefghijklmnopqrstuvwxyz0123456789abcde=",
			},
		},
	}
}

func targetTestService(environment *runTargetEnvironmentStore, repo model.Repository) (Service, *directTriggerPipelineRunStore) {
	projectId, repositoryId := "project-1", "repo-1"
	pipeline := model.Pipeline{Id: "pipeline-1", ProjectId: &projectId, RepositoryId: &repositoryId,
		Kind: model.PipelineKindApplication, Version: 1, VariableDeclarations: `[]`}
	snapshot := model.PipelineSnapshot{Id: "snapshot-1", PipelineVersion: pipeline.Version, StagesSnapshot: `[]`}
	pipelineStore := &runTargetPipelineStore{directTriggerPipelineStore: directTriggerPipelineStore{pipeline: pipeline}, snapshot: snapshot}
	runStore := &directTriggerPipelineRunStore{}
	service := Service{store: stores{project: directTriggerProjectStore{}, repository: directTriggerRepositoryStore{repository: repo},
		pipeline: pipelineStore, pipelineRun: runStore}, environments: environment,
		targetResolver: environmentsvc.NewTargetResolver(environment, nil, "", "node-a"),
		workspace:      directTriggerWorkspace{}}
	return service, runStore
}

type directTriggerWorkspace struct{ pipelinerunport.Workspace }

func (directTriggerWorkspace) WorkspaceForTarget(context.Context, environmentport.Target) (pipelinerunport.Workspace, error) {
	return directTriggerWorkspace{}, nil
}

func TestTriggerAndRetryUseCurrentEnvironmentWithoutRequiringProbe(t *testing.T) {
	for _, action := range []string{"trigger", "retry"} {
		for _, scenario := range []string{"stale local", "failed local", "unbound ssh"} {
			t.Run(action+"/"+scenario, func(t *testing.T) {
				target := readyLocalTarget()
				switch scenario {
				case "stale local":
					target.Environment.TargetRevision++
				case "failed local":
					probeStatus := model.EnvironmentProbeStatusFailed
					target.Access.LastProbeStatus = &probeStatus
				case "unbound ssh":
					target = readySSHTarget()
				}
				store := &runTargetEnvironmentStore{target: target}
				repo := model.Repository{Id: "repo-1", Code: "repo", RepositoryType: model.RepositoryTypeRemoteGit,
					RepositoryUrl: "https://git.example.test/repo.git", DefaultBranch: "main"}
				service, runStore := targetTestService(store, repo)
				var err error
				if action == "retry" {
					runStore.run = model.PipelineRun{Id: "previous", PipelineId: "pipeline-1", Status: status.WorkStatusFaulted,
						VariablesSnapshot: `[]`}
					_, err = service.RetryPipelineRun(context.Background(), "user-1", "project-1", "previous")
				} else {
					_, err = service.TriggerPipeline(context.Background(), "user-1", "project-1", "pipeline-1", "")
				}
				if scenario == "unbound ssh" {
					if err == nil || !apperror.IsKind(err, apperror.KindValidation) || runStore.createdRun != nil {
						t.Fatalf("%s error=%v, created=%v", action, err, runStore.createdRun)
					}
					return
				}
				if err != nil || runStore.createdRun == nil || runStore.createdRun.EnvironmentTargetRevision == nil || *runStore.createdRun.EnvironmentTargetRevision != target.Environment.TargetRevision {
					t.Fatalf("%s error=%v, created=%v", action, err, runStore.createdRun)
				}
			})
		}
	}
}

func TestSSHTriggerRejectsUnusableRepositoryBeforeSnapshot(t *testing.T) {
	for _, testCase := range []struct{ name, repositoryType, url, want string }{
		{"local directory", model.RepositoryTypeLocalDirectory, "/srv/source", "Local directory"},
		{"git ssh", model.RepositoryTypeRemoteGit, "git@example.test:org/repo.git", "HTTPS Git"},
		{"git http", model.RepositoryTypeRemoteGit, "http://example.test/repo.git", "HTTPS Git"},
		{"malformed https", model.RepositoryTypeRemoteGit, "https:///repo.git", "HTTPS Git"},
		{"valid https runner unavailable", model.RepositoryTypeRemoteGit, "https://example.test/repo.git", "not installed"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			store := &runTargetEnvironmentStore{target: readySSHTarget()}
			repo := model.Repository{Id: "repo-1", Code: "repo", RepositoryType: testCase.repositoryType,
				RepositoryUrl: testCase.url, DefaultBranch: "main"}
			service, runStore := targetTestService(store, repo)
			service.targetResolver = directTriggerTargetResolver{target: store.target}
			_, err := service.TriggerPipeline(context.Background(), "user-1", "project-1", "pipeline-1", "")
			if err == nil || !strings.Contains(err.Error(), testCase.want) || runStore.createdRun != nil ||
				service.store.pipeline.(*runTargetPipelineStore).snapshotRequested {
				t.Fatalf("error=%v, created=%v", err, runStore.createdRun)
			}
		})
	}
}

func TestRunTargetSnapshotAndRetryBindsCurrentEnvironment(t *testing.T) {
	environment := &runTargetEnvironmentStore{target: readyLocalTarget()}
	repo := model.Repository{Id: "repo-1", Code: "repo", RepositoryType: model.RepositoryTypeLocalDirectory,
		RepositoryUrl: "/srv/source", DefaultBranch: "main"}
	service, runStore := targetTestService(environment, repo)
	first, err := service.TriggerPipeline(context.Background(), "user-1", "project-1", "pipeline-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if first.Run.EnvironmentId == nil || *first.Run.EnvironmentId != environment.target.Environment.Id ||
		first.Run.EnvironmentTargetRevision == nil || *first.Run.EnvironmentTargetRevision != 1 ||
		first.Run.EnvironmentAccessId == nil || *first.Run.EnvironmentAccessId != environment.target.Access.Id ||
		first.Run.EnvironmentAccessRevision == nil || *first.Run.EnvironmentAccessRevision != 1 ||
		first.Run.SSHCredentialId != nil {
		t.Fatalf("first run target: %+v", first.Run)
	}
	runStore.run = first.Run
	environment.target.Environment.TargetRevision = 2
	environment.target.Access.Revision = 2
	environment.target.Access.LastProbeRevision = &environment.target.Access.Revision
	second, err := service.RetryPipelineRun(context.Background(), "user-1", "project-1", first.Run.Id)
	if err != nil {
		t.Fatal(err)
	}
	if second.Run.RetryOf == nil || *second.Run.RetryOf != first.Run.Id ||
		second.Run.EnvironmentTargetRevision == nil || *second.Run.EnvironmentTargetRevision != 2 ||
		second.Run.EnvironmentAccessRevision == nil || *second.Run.EnvironmentAccessRevision != 2 {
		t.Fatalf("retry target: %+v", second.Run)
	}
}

func TestQueuedRunRejectsChangedTargetBeforeLocalSideEffects(t *testing.T) {
	for _, testCase := range []struct {
		name   string
		mutate func(*environmentport.Target)
	}{
		{"environment revision", func(target *environmentport.Target) { target.Environment.TargetRevision++ }},
		{"environment identity", func(target *environmentport.Target) { target.Environment.Id = "replacement" }},
		{"access identity", func(target *environmentport.Target) { target.Access.Id = "access-other" }},
		{"access revision", func(target *environmentport.Target) { target.Access.Revision++ }},
		{"credential revision", func(target *environmentport.Target) { target.Access.SSH.CredentialRevision++ }},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			target := readySSHTarget()
			run := model.PipelineRun{Id: "run-1", CreatedAt: time.Now()}
			applyRunTargetSnapshot(&run, target)
			ssh := *target.Access.SSH
			target.Access.SSH = &ssh
			testCase.mutate(&target)
			store := &runTargetEnvironmentStore{target: target}
			service := ExecutionService{environments: store, targetResolver: directTriggerTargetResolver{target: target}}
			_, err := service.resolveQueuedTarget(context.Background(), "project-1", run)
			if err == nil || !strings.Contains(err.Error(), "retry run") {
				t.Fatalf("changed target error = %v", err)
			}
		})
	}
}

func TestHistoricalRunOnlyReadsUnchangedLocalTarget(t *testing.T) {
	now := time.Now()
	target := readyLocalTarget()
	target.Environment.CreatedAt = now.Add(-time.Hour)
	target.Environment.UpdatedAt = now.Add(-time.Minute)
	store := &runTargetEnvironmentStore{target: target}
	service := Service{environments: store, targetResolver: directTriggerTargetResolver{target: target}, workspace: directTriggerWorkspace{}}
	run := model.PipelineRun{CreatedAt: now, Id: "historical"}
	if _, err := service.runtimeForRun(context.Background(), "project-1", run); err != nil {
		t.Fatal(err)
	}
	store.target.Environment.UpdatedAt = now.Add(-time.Millisecond)
	if _, err := service.runtimeForRun(context.Background(), "project-1", run); err == nil {
		t.Fatal("same-second timestamps cannot prove a historical local target is unchanged")
	}
	store.target.Environment.UpdatedAt = now.Add(time.Second)
	if _, err := service.runtimeForRun(context.Background(), "project-1", run); err == nil {
		t.Fatal("changed local environment cannot locate historical run")
	}
}

func TestSSHRunNeverSelectsControlPlaneResources(t *testing.T) {
	target := readySSHTarget()
	service := Service{environments: &runTargetEnvironmentStore{target: target}, workspace: directTriggerWorkspace{}}
	run := model.PipelineRun{Id: "run-1"}
	applyRunTargetSnapshot(&run, target)
	_, err := service.runtimeForRun(context.Background(), "project-1", run)
	if err == nil || !strings.Contains(err.Error(), "resolver is not configured") {
		t.Fatalf("SSH workspace error = %v", err)
	}
}

type queuedRunStore struct {
	pipelineExecutionStore
	run              model.PipelineRun
	loadedRepository bool
	completedStatus  string
	completedMessage string
}

func (store *queuedRunStore) BeginPipelineRun(context.Context, string, string) (bool, error) {
	return true, nil
}

func (store *queuedRunStore) PipelineRun(context.Context, string, string) (model.PipelineRun, error) {
	return store.run, nil
}

func (store *queuedRunStore) Repository(context.Context, string) (model.Repository, error) {
	store.loadedRepository = true
	return model.Repository{Id: "repo-1", RepositoryType: model.RepositoryTypeRemoteGit, RepositoryUrl: "https://git.example.test/repo.git"}, nil
}

func (store *queuedRunStore) CompletePipelineRun(_ context.Context, _, _ string, statusValue, message string) (bool, error) {
	store.completedStatus, store.completedMessage = statusValue, message
	return true, nil
}

func TestQueuedRunFailsBeforeRepositoryAccessOnTargetChange(t *testing.T) {
	target := readyLocalTarget()
	run := model.PipelineRun{Id: "run-1", RepositoryId: "repo-1"}
	applyRunTargetSnapshot(&run, target)
	target.Environment.TargetRevision++
	store := &queuedRunStore{run: run}
	service := ExecutionService{environments: &runTargetEnvironmentStore{target: target},
		targetResolver: directTriggerTargetResolver{target: target}, executionStore: store, executionTimeout: time.Minute,
		workspace: directTriggerWorkspace{}}
	if err := service.ExecutePipelineRun(context.Background(), pipelinerundto.ExecutePipelineRunInput{
		ProjectId: "project-1", PipelineRunId: run.Id,
	}); err != nil {
		t.Fatal(err)
	}
	if store.loadedRepository || store.completedStatus != status.WorkStatusFaulted ||
		!strings.Contains(store.completedMessage, "retry run") {
		t.Fatalf("queued run: repository accessed=%v status=%q message=%q",
			store.loadedRepository, store.completedStatus, store.completedMessage)
	}
}

func TestQueuedSSHRunCannotFallBackToLocalRunner(t *testing.T) {
	target := readySSHTarget()
	run := model.PipelineRun{Id: "run-1", RepositoryId: "repo-1"}
	applyRunTargetSnapshot(&run, target)
	store := &queuedRunStore{run: run}
	service := ExecutionService{environments: &runTargetEnvironmentStore{target: target},
		targetResolver: directTriggerTargetResolver{target: target}, executionStore: store, executionTimeout: time.Minute,
		workspace: directTriggerWorkspace{}}
	if err := service.ExecutePipelineRun(context.Background(), pipelinerundto.ExecutePipelineRunInput{
		ProjectId: "project-1", PipelineRunId: run.Id,
	}); err != nil {
		t.Fatal(err)
	}
	if store.completedStatus != status.WorkStatusFaulted ||
		!strings.Contains(store.completedMessage, "runtime is not configured") {
		t.Fatalf("SSH run status=%q message=%q", store.completedStatus, store.completedMessage)
	}
}

type runTargetLogStore struct {
	*directTriggerPipelineRunStore
	stageRun model.PipelineStageRun
}

func (store runTargetLogStore) PipelineStageRun(context.Context, string, string) (model.PipelineStageRun, error) {
	return store.stageRun, nil
}

func TestChangedRunTargetCannotReadControlPlaneStageLog(t *testing.T) {
	target := readyLocalTarget()
	run := model.PipelineRun{Id: "run-1"}
	applyRunTargetSnapshot(&run, target)
	target.Environment.TargetRevision++
	store := runTargetLogStore{directTriggerPipelineRunStore: &directTriggerPipelineRunStore{run: run},
		stageRun: model.PipelineStageRun{Id: "stage-run-1", PipelineRunId: run.Id}}
	service := Service{store: stores{project: directTriggerProjectStore{}, pipelineRun: store},
		environments: &runTargetEnvironmentStore{target: target}, targetResolver: directTriggerTargetResolver{target: target}, workspace: directTriggerWorkspace{}}
	_, err := service.OpenStageLogStream(context.Background(), "user-1", "project-1", run.Id, store.stageRun.Id, "")
	if err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("log read after target change error = %v", err)
	}
}
