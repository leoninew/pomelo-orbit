package deploymentsvc

import (
	"context"
	"strings"
	"testing"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const testRegistrySecretKey = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="

type fakeRegistryReader struct {
	items map[string]model.ArtifactRegistry
}

func (f fakeRegistryReader) ArtifactRegistriesByIds(_ context.Context, ids []string) (map[string]model.ArtifactRegistry, error) {
	result := make(map[string]model.ArtifactRegistry, len(ids))
	for _, id := range ids {
		if item, ok := f.items[id]; ok {
			result[id] = item
		}
	}
	return result, nil
}

type fakeCredentialReader struct {
	items map[string]model.Credential
	calls int
}

func (f *fakeCredentialReader) RegistryCredential(_ context.Context, id string) (model.Credential, error) {
	f.calls++
	item, ok := f.items[id]
	if !ok {
		return model.Credential{}, repository.ErrNotFound
	}
	return item, nil
}

func encryptedTestRegistryCred(t *testing.T, id string, revision int64, raw string) model.Credential {
	t.Helper()
	encrypted, err := security.EncryptString(testRegistrySecretKey, raw)
	if err != nil {
		t.Fatal(err)
	}
	return model.Credential{Id: id, Name: id, Type: model.CredentialTypeRegistry, EncryptedData: encrypted, Revision: revision}
}

func strPtr(v string) *string { return &v }

func TestResolveRegistryAuthTargets(t *testing.T) {
	cred1 := encryptedTestRegistryCred(t, "cred-1", 3, "user1:secret1")
	cred2 := encryptedTestRegistryCred(t, "cred-2", 5, "user2:secret2")

	t.Run("skips public registries and deduplicates normalized docker.io", func(t *testing.T) {
		registries := fakeRegistryReader{items: map[string]model.ArtifactRegistry{
			"reg-public": {Id: "reg-public", Name: "Public", Host: "ghcr.io", PullCredentialId: nil},
			"reg-hub-1":  {Id: "reg-hub-1", Name: "Hub Alias", Host: "index.docker.io", PullCredentialId: strPtr("cred-1")},
			"reg-hub-2":  {Id: "reg-hub-2", Name: "Hub Canonical", Host: "DOCKER.IO", PullCredentialId: strPtr("cred-1")},
			"reg-priv":   {Id: "reg-priv", Name: "Private", Host: "reg.example.com", PullCredentialId: strPtr("cred-2")},
		}}
		creds := &fakeCredentialReader{items: map[string]model.Credential{"cred-1": cred1, "cred-2": cred2}}
		svc := Service{registries: registries, credentials: creds, secretKey: testRegistrySecretKey}
		plan := model.EffectiveServicePlan{Components: []model.EffectiveServiceComponent{
			{Name: "pub", ArtifactRegistryId: strPtr("reg-public")},
			{Name: "hub1", ArtifactRegistryId: strPtr("reg-hub-1")},
			{Name: "hub2", ArtifactRegistryId: strPtr("reg-hub-2")},
			{Name: "priv", ArtifactRegistryId: strPtr("reg-priv")},
		}}
		targets, err := svc.resolveRegistryAuthTargets(context.Background(), plan)
		if err != nil {
			t.Fatal(err)
		}
		if len(targets) != 2 {
			t.Fatalf("targets = %+v, want 2", targets)
		}
		if targets[0].Host != "docker.io" || targets[0].CredentialId != "cred-1" || targets[0].CredentialRevision != 3 {
			t.Fatalf("unexpected target[0]: %+v", targets[0])
		}
		if targets[1].Host != "reg.example.com" || targets[1].CredentialId != "cred-2" || targets[1].CredentialRevision != 5 {
			t.Fatalf("unexpected target[1]: %+v", targets[1])
		}
	})

	t.Run("rejects same host with different pull credentials", func(t *testing.T) {
		registries := fakeRegistryReader{items: map[string]model.ArtifactRegistry{
			"reg-a": {Id: "reg-a", Name: "Reg A", Host: "index.docker.io", PullCredentialId: strPtr("cred-1")},
			"reg-b": {Id: "reg-b", Name: "Reg B", Host: "docker.io", PullCredentialId: strPtr("cred-2")},
		}}
		creds := &fakeCredentialReader{items: map[string]model.Credential{"cred-1": cred1, "cred-2": cred2}}
		svc := Service{registries: registries, credentials: creds, secretKey: testRegistrySecretKey}
		plan := model.EffectiveServicePlan{Components: []model.EffectiveServiceComponent{
			{Name: "a", ArtifactRegistryId: strPtr("reg-a")},
			{Name: "b", ArtifactRegistryId: strPtr("reg-b")},
		}}
		if _, err := svc.resolveRegistryAuthTargets(context.Background(), plan); !apperror.IsKind(err, apperror.KindConflict) {
			t.Fatalf("expected conflict error, got %v", err)
		}
	})

	t.Run("rejects missing registry and missing or corrupted credential", func(t *testing.T) {
		plan := model.EffectiveServicePlan{Components: []model.EffectiveServiceComponent{
			{Name: "a", ArtifactRegistryId: strPtr("reg-a")},
		}}
		svc := Service{registries: fakeRegistryReader{}, credentials: &fakeCredentialReader{}, secretKey: testRegistrySecretKey}
		if _, err := svc.resolveRegistryAuthTargets(context.Background(), plan); !apperror.IsKind(err, apperror.KindNotFound) {
			t.Fatalf("expected not found for missing registry, got %v", err)
		}

		svc.registries = fakeRegistryReader{items: map[string]model.ArtifactRegistry{
			"reg-a": {Id: "reg-a", Name: "Reg A", Host: "reg.example.com", PullCredentialId: strPtr("cred-missing")},
		}}
		if _, err := svc.resolveRegistryAuthTargets(context.Background(), plan); !apperror.IsKind(err, apperror.KindNotFound) {
			t.Fatalf("expected not found for missing credential, got %v", err)
		}

		svc.registries = fakeRegistryReader{items: map[string]model.ArtifactRegistry{
			"reg-a": {Id: "reg-a", Name: "Reg A", Host: "reg.example.com", PullCredentialId: strPtr("cred-bad")},
		}}
		svc.credentials = &fakeCredentialReader{items: map[string]model.Credential{
			"cred-bad": {Id: "cred-bad", Type: model.CredentialTypeRegistry, EncryptedData: "not-valid-ciphertext"},
		}}
		if _, err := svc.resolveRegistryAuthTargets(context.Background(), plan); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("expected validation error for corrupt credential, got %v", err)
		}
	})
}

func TestDeployAndRestartFreezeRegistryAuthTargetsAndWorkerDecrypts(t *testing.T) {
	cred := encryptedTestRegistryCred(t, "cred-1", 7, "deployer:super-secret-token")
	for _, op := range []string{"deploy", "restart"} {
		for _, gateway := range []bool{false, true} {
			name := op
			if gateway {
				name += "/gateway"
			}
			t.Run(name, func(t *testing.T) {
				executor, store, runtime, _ := independentDeploymentTestService(t, gateway)
				creds := &fakeCredentialReader{items: map[string]model.Credential{"cred-1": cred}}
				registries := fakeRegistryReader{items: map[string]model.ArtifactRegistry{
					"reg-1": {Id: "reg-1", Name: "Private Reg", Host: "reg.example.com", PullCredentialId: strPtr("cred-1")},
				}}
				store.components[0].ArtifactRegistryId = strPtr("reg-1")
				store.components[0].Image = "reg.example.com/team/app:v1"

				svc := Service{
					project:           store,
					application:       store,
					service:           store,
					deployment:        store,
					commands:          lifecycleCommandsFake{},
					dispatcher:        directoryDispatcher{},
					targetResolver:    executor.targetResolver,
					transactionRunner: testDeploymentTransaction{},
					registries:        registries,
					credentials:       creds,
					secretKey:         testRegistrySecretKey,
				}
				config := &model.GatewayConfig{ApplicationId: "gateway-1", NetworkName: "traefik"}
				if gateway {
					config = testGatewayEnrichmentPlan("", "").Gateway
					config.ApplicationId = store.application.Id
				}
				svc.gatewayCoordinator = &gatewayDeploymentCoordinatorFake{gateway: config}

				var deploymentId string
				var err error
				if op == "deploy" {
					var res deploymentdto.DeployServiceResult
					res, err = svc.DeployService(context.Background(), "user-1", "project-1", store.service.Id, deploymentdto.DeployServiceInput{
						DeploymentDirectory: "/custom/demo", EnvironmentTargetRevision: 1,
					})
					deploymentId = res.DeploymentId
				} else {
					deploymentId, err = svc.RestartApplication(context.Background(), "user-1", "project-1", store.application.Id, deploymentdto.ServiceTargetInput{ServiceId: store.service.Id})
				}
				if err != nil {
					t.Fatal(err)
				}
				if store.deployment.OptionsJSON == nil || strings.Contains(*store.deployment.OptionsJSON, "super-secret-token") {
					t.Fatalf("options_json leaked secret or missing: %v", store.deployment.OptionsJSON)
				}
				opts, err := parseDeployOptions(store.deployment.OptionsJSON)
				if err != nil || len(opts.RegistryAuthTargets) != 1 {
					t.Fatalf("expected 1 frozen auth target, got %+v (err=%v)", opts.RegistryAuthTargets, err)
				}
				if got := opts.RegistryAuthTargets[0]; got.RegistryId != "reg-1" || got.Host != "reg.example.com" || got.CredentialId != "cred-1" || got.CredentialRevision != 7 {
					t.Fatalf("unexpected frozen target: %+v", got)
				}

				executor = executor.WithRegistryAuth(creds, testRegistrySecretKey)
				if op == "deploy" {
					err = executor.ExecuteApplicationDeploy(context.Background(), "project-1", store.application.Id, deploymentId, false, 1)
				} else {
					err = executor.ExecuteApplicationRestart(context.Background(), "project-1", store.application.Id, deploymentId, 1)
				}
				if err != nil {
					t.Fatal(err)
				}
				if len(runtime.settings.RegistryCredentials) != 1 {
					t.Fatalf("expected 1 decrypted credential passed to Deploy, got %+v", runtime.settings.RegistryCredentials)
				}
				got := runtime.settings.RegistryCredentials[0]
				if got.Host != "reg.example.com" || got.Username != "deployer" || got.Password != "super-secret-token" {
					t.Fatalf("unexpected decrypted credential: %+v", got)
				}
			})
		}
	}
}

func TestExecutionFailsBeforeStagingWhenFrozenCredentialMissing(t *testing.T) {
	cred := encryptedTestRegistryCred(t, "cred-1", 1, "deployer:super-secret-token")
	executor, store, runtime, _ := independentDeploymentTestService(t, false)
	creds := &fakeCredentialReader{items: map[string]model.Credential{"cred-1": cred}}
	registries := fakeRegistryReader{items: map[string]model.ArtifactRegistry{
		"reg-1": {Id: "reg-1", Name: "Private", Host: "reg.example.com", PullCredentialId: strPtr("cred-1")},
	}}
	store.components[0].ArtifactRegistryId = strPtr("reg-1")
	store.components[0].Image = "reg.example.com/team/app:v1"
	svc := Service{
		project:           store,
		application:       store,
		service:           store,
		deployment:        store,
		commands:          lifecycleCommandsFake{},
		dispatcher:        directoryDispatcher{},
		targetResolver:    executor.targetResolver,
		transactionRunner: testDeploymentTransaction{},
		registries:        registries,
		credentials:       creds,
		secretKey:         testRegistrySecretKey,
		gatewayCoordinator: &gatewayDeploymentCoordinatorFake{
			gateway: &model.GatewayConfig{ApplicationId: "gateway-1", NetworkName: "traefik"},
		},
	}
	res, err := svc.DeployService(context.Background(), "user-1", "project-1", store.service.Id, deploymentdto.DeployServiceInput{
		DeploymentDirectory: "/custom/demo", EnvironmentTargetRevision: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	executor = executor.WithRegistryAuth(&fakeCredentialReader{}, testRegistrySecretKey)
	err = executor.ExecuteApplicationDeploy(context.Background(), "project-1", store.application.Id, res.DeploymentId, false, 1)
	if err == nil || !strings.Contains(err.Error(), "reg.example.com") {
		t.Fatalf("expected registry credential error, got %v", err)
	}
	if len(runtime.staged) != 0 || runtime.deployed {
		t.Fatal("execution must fail before staging or deploying when frozen credential cannot be loaded")
	}
}
