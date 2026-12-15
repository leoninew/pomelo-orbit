package pipelinerunsvc

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	applicationport "github.com/leoninew/pomelo-orbit/internal/application/application/port"
	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestForkBuildVersionCompletesBindingInForkTransaction(t *testing.T) {
	apiComponent, localComponent := "api", "worker"
	store := &forkBuildVersionStoreStub{
		binding: model.PipelineRunVersionBinding{SourceVersionId: "version-source"},
		registryArtifacts: []model.RegistryArtifact{{
			Id: "artifact-1", PipelineStageId: "stage-1", Name: "image",
			ImageRef: "registry.example/team/api:run-1", LocalImageSha256: "sha256:abc", SourceCommitSha: stringRef("0123456789012345678901234567890123456789"),
		}},
		outputs: []model.PipelineRunOutput{{
			Id: "output-local", PipelineStageId: "stage-1", Collector: "docker_image", Name: "worker-image",
			ImageRef: stringRef("local-worker:dev"), LocalImageSha256: stringRef("sha256:def"), SourceCommitSha: stringRef("0123456789012345678901234567890123456789"),
		}},
	}
	transactionRunner := &transactionRunnerStub{}
	forker := &buildVersionForkerStub{}
	projectId := "project-1"
	err := forkBuildVersion(context.Background(), store, transactionRunner, forker, projectId, model.PipelineRun{Id: "run-1", ProjectId: &projectId}, []model.StageDefinition{{
		Id: "stage-1", Name: "Build", Artifacts: []model.ArtifactConfig{
			{Name: "image", Collector: "docker_image", ComponentName: &apiComponent},
			{Name: "worker-image", Collector: "docker_image", ComponentName: &localComponent},
		},
	}}, "20260807170000")
	if err != nil {
		t.Fatal(err)
	}
	if !store.completedInTransaction || !forker.calledInTransaction {
		t.Fatal("version fork and binding completion must use the same transaction context")
	}
	if store.generatedVersionId != "version-generated" || store.generatedVersionLabel != "build-20260807170000" {
		t.Fatalf("binding=%q/%q", store.generatedVersionId, store.generatedVersionLabel)
	}
	if len(forker.input.Components) != 2 {
		t.Fatalf("fork input=%+v", forker.input)
	}
	pushedUpdate, localUpdate := forker.input.Components[0], forker.input.Components[1]
	if pushedUpdate.ComponentName != "api" || pushedUpdate.Image != "registry.example/team/api:run-1" || pushedUpdate.ArtifactId == nil || *pushedUpdate.ArtifactId != "artifact-1" {
		t.Fatalf("pushed update=%+v", pushedUpdate)
	}
	if localUpdate.ComponentName != "worker" || localUpdate.Image != "local-worker:dev" || localUpdate.ArtifactId != nil || localUpdate.LocalImageSha256 != "sha256:def" || localUpdate.SourceCommitSha != "0123456789012345678901234567890123456789" {
		t.Fatalf("local update=%+v", localUpdate)
	}
}

type pushStore struct {
	remoteExecutionStore
	credential model.Credential
	requested  []string
	forkChecks int
}

func (store *pushStore) RegistryCredential(_ context.Context, id string) (model.Credential, error) {
	store.requested = append(store.requested, id)
	return store.credential, nil
}

func (store *pushStore) PipelineRunVersionBinding(ctx context.Context, projectId, runId string) (model.PipelineRunVersionBinding, error) {
	store.forkChecks++
	return store.remoteExecutionStore.PipelineRunVersionBinding(ctx, projectId, runId)
}

type pushRunner struct {
	remoteRunnerStub
	inputs  []pipelinerunport.PublishImageInput
	digests []string
	failAt  int
}

func (runner *pushRunner) PublishImage(_ context.Context, input pipelinerunport.PublishImageInput) (pipelinerunport.PublishImageResult, error) {
	runner.inputs = append(runner.inputs, input)
	if len(runner.inputs) == runner.failAt {
		return pipelinerunport.PublishImageResult{}, errors.New("registry rejected push")
	}
	_, err := io.WriteString(input.LogWriter, input.TargetRef)
	var digest string
	if idx := len(runner.inputs) - 1; idx < len(runner.digests) {
		digest = runner.digests[idx]
	}
	return pipelinerunport.PublishImageResult{RemoteDigest: digest}, err
}

func TestExecuteArchivesImageOutputsInOrder(t *testing.T) {
	const digest1 = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	for _, test := range []struct {
		name              string
		failAt            int
		wantRegistryCount int
		wantOutputCount   int
	}{
		{"success", 0, 2, 1}, {"first push fails", 1, 0, 0}, {"second push fails", 2, 1, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			const key = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
			store := &pushStore{credential: model.Credential{EncryptedData: mustEncrypt(t, key, "publisher:pass:word")}}
			runner := &pushRunner{failAt: test.failAt, digests: []string{digest1, ""}}
			logs, workspace := &remoteLogStub{}, &remoteWorkspaceStub{}
			definitions := []model.StageDefinition{{Id: "build", Name: "Build", Artifacts: []model.ArtifactConfig{
				{Name: "{{ app }}", Collector: "docker_image", Reference: "app:local"},
				{Name: "local", Collector: "docker_image", Reference: "local:dev"},
				{Name: "worker", Collector: "docker_image", Reference: "worker:local"},
			}}}
			run := model.PipelineRun{Id: "42", ArchiveTargets: []model.RunArchiveTarget{
				{StageId: "build", ArtifactName: "worker", Host: "ROOT.EXAMPLE", ImageName: "job", Tag: "run-42", CredentialId: "root", RegistryId: "reg-root", RegistryName: "Root"},
				{StageId: "build", ArtifactName: "{{ app }}", Host: "CI.EXAMPLE:5000", Namespace: "team", ImageName: "api", Tag: "run-42", CredentialId: "team", RegistryId: "reg", RegistryName: "CI"},
			}}
			executor := Executor{store: store, secretKey: key, runner: runner, logStore: logs, workspace: workspace, logger: slog.New(slog.DiscardHandler), archiveTargets: bindArchiveTargets(definitions, run.ArchiveTargets)}
			variables := pipelinevariable.RuntimeVariables{Global: map[string]any{"app": "service"}}
			resolved, err := resolveStages(definitions, variables)
			if err != nil {
				t.Fatal(err)
			}
			ok, message := executor.Execute(t.Context(), t.Context(), "project", run, model.Repository{}, variables, resolved, map[string]model.PipelineStageRun{"build": {Id: "stage-run", StageId: "build"}})
			if ok != (test.failAt == 0) || len(store.registryArtifacts) != test.wantRegistryCount || len(store.outputs) != test.wantOutputCount || (test.failAt > 0 && (store.forkChecks != 0 || store.statuses["build"] != status.WorkStatusFaulted)) {
				t.Fatalf("ok=%t message=%q registry=%d outputs=%d stage=%s fork checks=%d", ok, message, len(store.registryArtifacts), len(store.outputs), store.statuses["build"], store.forkChecks)
			}
			const remoteRef = "ci.example:5000/team/api:run-42"
			if len(runner.inputs) == 0 || len(store.requested) != len(runner.inputs) || store.requested[0] != "team" {
				t.Fatalf("registry credentials=%v, pushes=%d", store.requested, len(runner.inputs))
			}
			first := runner.inputs[0]
			if first.RunId != run.Id || first.RegistryHost != "ci.example:5000" || first.TargetRef != remoteRef || first.ImageId != "sha256:remote-image" || first.Username != "publisher" || first.Password != "pass:word" {
				t.Fatal("publisher did not receive the frozen destination, local ID and credential")
			}
			if test.wantRegistryCount >= 1 && test.wantOutputCount >= 1 {
				pushed, local := store.registryArtifacts[0], store.outputs[0]
				if pushed.Name != "service" || pushed.ProjectId != "project" || pushed.ImageRef != remoteRef ||
					pushed.LocalImageSha256 != first.ImageId || pushed.ArtifactRegistryId == nil || *pushed.ArtifactRegistryId != "reg" ||
					pushed.ArtifactRegistryName != "CI" || pushed.RegistryHost != "CI.EXAMPLE:5000" || pushed.RegistryNamespace != "team" ||
					pushed.ImageName != "api" || pushed.Tag != "run-42" || pushed.RemoteDigest == nil || *pushed.RemoteDigest != digest1 ||
					local.Collector != "docker_image" || local.ImageRef == nil || *local.ImageRef != "local:dev" {
					t.Fatalf("stored registry=%+v local=%+v", store.registryArtifacts, store.outputs)
				}
				if len(runner.inputs) != 2 || runner.inputs[1].TargetRef != "root.example/job:run-42" || store.requested[1] != "root" {
					t.Fatal("second push did not use its own target")
				}
			}
		})
	}
}

func TestValidatePipelineRunOutputPayload(t *testing.T) {
	tests := []struct {
		name    string
		output  model.PipelineRunOutput
		wantErr bool
	}{
		{
			name:   "file",
			output: model.PipelineRunOutput{Collector: "file", Location: stringRef("/data/report.txt")},
		},
		{
			name: "command",
			output: model.PipelineRunOutput{
				Collector: "command", Value: stringRef("abc"), ValueFormat: stringRef("text"),
			},
		},
		{
			name: "docker image",
			output: model.PipelineRunOutput{
				Collector: "docker_image", ImageRef: stringRef("local/api:build"), LocalImageSha256: stringRef("sha256:abc"),
			},
		},
		{
			name: "file cannot include a value",
			output: model.PipelineRunOutput{
				Collector: "file", Location: stringRef("/data/report.txt"), Value: stringRef("unexpected"),
			},
			wantErr: true,
		},
		{
			name: "command requires a supported value format",
			output: model.PipelineRunOutput{
				Collector: "command", Value: stringRef("abc"), ValueFormat: stringRef("json"),
			},
			wantErr: true,
		},
		{
			name:    "docker image requires its digest",
			output:  model.PipelineRunOutput{Collector: "docker_image", ImageRef: stringRef("local/api:build")},
			wantErr: true,
		},
		{
			name:    "unknown collector",
			output:  model.PipelineRunOutput{Collector: "archive"},
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validatePipelineRunOutputPayload(test.output)
			if (err != nil) != test.wantErr {
				t.Fatalf("validatePipelineRunOutputPayload() error = %v, wantErr %t", err, test.wantErr)
			}
		})
	}
}

type transactionContextKey struct{}

type forkBuildVersionStoreStub struct {
	binding                model.PipelineRunVersionBinding
	registryArtifacts      []model.RegistryArtifact
	outputs                []model.PipelineRunOutput
	completedInTransaction bool
	generatedVersionId     string
	generatedVersionLabel  string
}

func (s *forkBuildVersionStoreStub) PipelineRunVersionBinding(context.Context, string, string) (model.PipelineRunVersionBinding, error) {
	return s.binding, nil
}

func (s *forkBuildVersionStoreStub) ListRegistryArtifactsByRun(context.Context, string, string) ([]model.RegistryArtifact, error) {
	return s.registryArtifacts, nil
}

func (s *forkBuildVersionStoreStub) ListPipelineRunOutputsByRun(context.Context, string, string) ([]model.PipelineRunOutput, error) {
	return s.outputs, nil
}

func (s *forkBuildVersionStoreStub) CompletePipelineRunVersionBinding(ctx context.Context, _ string, _ string, versionId string, label string) error {
	s.completedInTransaction, _ = ctx.Value(transactionContextKey{}).(bool)
	s.generatedVersionId, s.generatedVersionLabel = versionId, label
	return nil
}

type transactionRunnerStub struct{}

func (s *transactionRunnerStub) RunInTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(context.WithValue(ctx, transactionContextKey{}, true))
}

type buildVersionForkerStub struct {
	calledInTransaction bool
	input               applicationport.BuildVersionForkInput
}

func (s *buildVersionForkerStub) ForkVersionForBuild(ctx context.Context, input applicationport.BuildVersionForkInput) (model.Version, error) {
	s.calledInTransaction, _ = ctx.Value(transactionContextKey{}).(bool)
	s.input = input
	return model.Version{Id: "version-generated", Label: input.Label}, nil
}

func stringRef(value string) *string { return &value }

func TestAuthenticatedRepositoryUrlRewritesGiteaToken(t *testing.T) {
	const secretKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	encrypted, err := security.EncryptString(secretKey, "alice:gitea-access-token")
	if err != nil {
		t.Fatal(err)
	}
	executor := Executor{secretKey: secretKey}
	credential := model.Credential{Type: model.CredentialTypeGit, Subtype: model.CredentialSubtypeGiteaToken, EncryptedData: encrypted}

	got, err := executor.authenticatedRepositoryUrl("https://git.example.com:3000/org/repo.git", credential)
	if err != nil {
		t.Fatal(err)
	}
	want := "https://alice:gitea-access-token@git.example.com:3000/org/repo.git"
	if got != want {
		t.Fatalf("url=%q want %q", got, want)
	}

	_, err = executor.authenticatedRepositoryUrl("https://git.example.com/org/repo.git", model.Credential{Type: model.CredentialTypeGit, Subtype: model.CredentialSubtypeGiteaToken, EncryptedData: mustEncrypt(t, secretKey, "gitea-access-token")})
	if err == nil || !strings.Contains(err.Error(), "gitea_token credential must be username:token") {
		t.Fatalf("expected username:token validation error, got %v", err)
	}
}

func mustEncrypt(t *testing.T, secretKey, plain string) string {
	t.Helper()
	encrypted, err := security.EncryptString(secretKey, plain)
	if err != nil {
		t.Fatal(err)
	}
	return encrypted
}
