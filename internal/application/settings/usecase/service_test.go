package settingssvc

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	settingsdto "github.com/leoninew/pomelo-orbit/internal/application/settings/dto"
	"github.com/leoninew/pomelo-orbit/internal/common/envfile"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/config"
)

func TestSettingsServiceFailClosedOnNilDependencies(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct {
		name string
		svc  Service
	}{
		{"zero service", Service{}},
		{"nil runtime", New(nil, &fakeEnvStore{})},
		{"nil envStore", New(&config.Runtime{}, nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.svc.Config(ctx); !apperror.IsKind(err, apperror.KindInternal) {
				t.Fatalf("Config err = %v, want KindInternal", err)
			}
			if _, err := tc.svc.Update(ctx, "rev", []settingsdto.Update{{Key: "app__debug", Value: true}}, nil); !apperror.IsKind(err, apperror.KindInternal) {
				t.Fatalf("Update err = %v, want KindInternal", err)
			}
			if _, err := tc.svc.Reset(ctx, "rev", []string{"app__debug"}); !apperror.IsKind(err, apperror.KindInternal) {
				t.Fatalf("Reset err = %v, want KindInternal", err)
			}
		})
	}
}

func TestSettingsServiceInputValidationAndStoreErrorMappings(t *testing.T) {
	runtime, _ := loadUnitSettingsRuntime(t)
	store := &fakeEnvStore{values: map[string]string{}}
	svc := New(runtime, store)
	ctx := t.Context()

	initial, err := svc.Config(ctx)
	if err != nil {
		t.Fatal(err)
	}

	// Empty revision, empty changes, unknown key, repeated key, and update+reset overlap -> KindValidation.
	for _, tc := range []struct {
		name      string
		rev       string
		updates   []settingsdto.Update
		resetKeys []string
	}{
		{"empty revision", "", []settingsdto.Update{{Key: "app__debug", Value: true}}, nil},
		{"empty changes", initial.Revision, nil, nil},
		{"unknown update key", initial.Revision, []settingsdto.Update{{Key: "unknown__key", Value: "x"}}, nil},
		{"duplicate update key", initial.Revision, []settingsdto.Update{{Key: "app__debug", Value: true}, {Key: "app__debug", Value: false}}, nil},
		{"unknown reset key", initial.Revision, nil, []string{"unknown__key"}},
		{"duplicate reset key", initial.Revision, nil, []string{"app__debug", "app__debug"}},
		{"same key updated and reset", initial.Revision, []settingsdto.Update{{Key: "app__debug", Value: true}}, []string{"app__debug"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.Update(ctx, tc.rev, tc.updates, tc.resetKeys); !apperror.IsKind(err, apperror.KindValidation) {
				t.Fatalf("err = %v, want KindValidation", err)
			}
		})
	}

	// ErrBusy -> 503 settings_store_busy.
	store.loadErr = envfile.ErrBusy
	_, err = svc.Config(ctx)
	if classified := apperror.Classify(err); !apperror.IsKind(err, apperror.KindUnavailable) || classified.Code != "settings_store_busy" {
		t.Fatalf("busy Config err = %v (%+v)", err, classified)
	}
	store.loadErr = nil

	store.mutateErr = envfile.ErrBusy
	_, err = svc.Update(ctx, initial.Revision, []settingsdto.Update{{Key: "app__debug", Value: true}}, nil)
	if classified := apperror.Classify(err); !apperror.IsKind(err, apperror.KindUnavailable) || classified.Code != "settings_store_busy" {
		t.Fatalf("busy Update err = %v (%+v)", err, classified)
	}

	// ErrEntryTooLarge -> 400 KindValidation.
	store.mutateErr = envfile.ErrEntryTooLarge
	_, err = svc.Update(ctx, initial.Revision, []settingsdto.Update{{Key: "app__name", Value: "oversized"}}, nil)
	if !apperror.IsKind(err, apperror.KindValidation) || !strings.Contains(err.Error(), "exceeds maximum allowed size") {
		t.Fatalf("oversized Update err = %v, want KindValidation", err)
	}
	store.mutateErr = nil

	// Generic store error -> 500 KindInternal.
	store.loadErr = errors.New("disk IO error")
	if _, err := svc.Config(ctx); !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("generic store err = %v, want KindInternal", err)
	}
}

func TestSettingsServiceBrokenOverrideAndDerivedWorkerId(t *testing.T) {
	runtime, _ := loadUnitSettingsRuntime(t)
	ctx := t.Context()

	// Empty worker__id in valid config marks worker__id as derived with NextValueKnown=false.
	cleanStore := &fakeEnvStore{values: map[string]string{}}
	cleanCfg, err := New(runtime, cleanStore).Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	workerItem := findConfigItem(t, cleanCfg, "worker__id")
	if workerItem.NextValue != nil || workerItem.NextValueKnown || workerItem.NextSource != "derived" {
		t.Fatalf("worker__id derived semantics = %+v", workerItem)
	}

	// Corrupt override values keep Config() readable while flagging NextConfigError & PendingRestart.
	brokenStore := &fakeEnvStore{values: map[string]string{
		"POMELO_ORBIT_SERVER__PORT": "not-an-integer",
	}}
	brokenCfg, err := New(runtime, brokenStore).Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if brokenCfg.NextConfigError == "" || !brokenCfg.PendingRestart {
		t.Fatalf("expected NextConfigError & PendingRestart on broken override, got %+v", brokenCfg)
	}
	portItem := findConfigItem(t, brokenCfg, "server__port")
	if portItem.NextValueKnown || !portItem.PendingRestart || !portItem.IsOverridden || portItem.OverrideValue != "not-an-integer" {
		t.Fatalf("unexpected broken server__port item: %+v", portItem)
	}
}

func TestSettingsServiceBaseConfigReadFailureMapsToInternalWithoutLeakingPath(t *testing.T) {
	runtime, tempDir := loadUnitSettingsRuntime(t)
	store := &fakeEnvStore{values: map[string]string{}}
	svc := New(runtime, store)
	ctx := t.Context()

	initial, err := svc.Config(ctx)
	if err != nil {
		t.Fatal(err)
	}

	// Remove base config file to simulate host config read failure during Update.
	if err := os.Remove(filepath.Join(tempDir, config.DefaultConfigFile)); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Update(ctx, initial.Revision, []settingsdto.Update{{Key: "app__debug", Value: true}}, nil)
	if !apperror.IsKind(err, apperror.KindInternal) {
		t.Fatalf("unreadable base config err = %v, want KindInternal", err)
	}
	if strings.Contains(err.Error(), tempDir) {
		t.Fatalf("error leaked host tempDir %q: %v", tempDir, err)
	}
}

func loadUnitSettingsRuntime(t *testing.T) (*config.Runtime, string) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "configs", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range os.Environ() {
		key, value, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, config.EnvPrefix) {
			t.Setenv(key, value)
			if err := os.Unsetenv(key); err != nil {
				t.Fatal(err)
			}
		}
	}
	tempDir := t.TempDir()
	t.Chdir(tempDir)
	if err := os.MkdirAll("configs", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config.DefaultConfigFile, content, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("POMELO_ORBIT_JWT__SECRET_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	t.Setenv("POMELO_ORBIT_WORKER__ID", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Runtime, tempDir
}

func findConfigItem(t *testing.T, response settingsdto.SystemConfig, key string) settingsdto.ConfigItem {
	t.Helper()
	for _, item := range response.Items {
		if item.Key == key {
			return item
		}
	}
	t.Fatalf("missing configuration item %s", key)
	return settingsdto.ConfigItem{}
}

type fakeEnvStore struct {
	values    map[string]string
	loadErr   error
	mutateErr error
}

func (s *fakeEnvStore) Load(context.Context) (map[string]string, error) {
	if s.loadErr != nil {
		return nil, s.loadErr
	}
	if s.values == nil {
		return map[string]string{}, nil
	}
	return maps.Clone(s.values), nil
}

func (s *fakeEnvStore) Mutate(_ context.Context, change func(map[string]string) error) (map[string]string, error) {
	if s.mutateErr != nil {
		return nil, s.mutateErr
	}
	candidate := map[string]string{}
	if s.values != nil {
		candidate = maps.Clone(s.values)
	}
	if err := change(candidate); err != nil {
		return nil, err
	}
	s.values = candidate
	return maps.Clone(s.values), nil
}
