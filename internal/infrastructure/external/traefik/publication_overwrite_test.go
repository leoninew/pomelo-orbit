package traefik

import (
	"context"
	"errors"
	"path"
	"strings"
	"testing"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

func TestPublishRouteForceOverwriteHandlesExternalEditsRollbackAndOwnership(t *testing.T) {
	t.Run("rejects external edit when false and overwrites when true", func(t *testing.T) {
		runtime := newRouteRuntimeFake()
		runtime.autoAPI = true
		m := newRouteManager(routeTargetResolver{}, runtime, testRouteTimeouts(), func() bool { return false })
		route := publicationTestRoute("api")
		publishTestRoute(t, m, route)

		externalBody := []byte("# external edit\nhttp:\n  routers: {}\n")
		runtime.files[activeTestPath(route.Name)] = externalBody

		fp := testPublicationFingerprint(t, m, route.Id)
		if _, err := m.PublishRoute(context.Background(), "project-1", testGateway(), route, fp, false); apperror.Classify(err).Code != "route_sync_file_changed" {
			t.Fatalf("expected route_sync_file_changed, got %v", err)
		}
		if string(runtime.files[activeTestPath(route.Name)]) != string(externalBody) {
			t.Fatal("failed non-force publish modified external file")
		}

		// Re-publishing the exact same desired config with forceOverwrite=true bypasses publicationUnchanged.
		result, err := m.PublishRoute(context.Background(), "project-1", testGateway(), route, testPublicationFingerprint(t, m, route.Id), true)
		if err != nil || result.FileCommit != "committed" || result.ConfigurationMatch != "matched" {
			t.Fatalf("forceOverwrite failed: result=%+v err=%v", result, err)
		}
		if !strings.Contains(string(runtime.files[activeTestPath(route.Name)]), route.TargetUrl) {
			t.Fatalf("forceOverwrite did not restore desired file: %s", runtime.files[activeTestPath(route.Name)])
		}
		backup := path.Join("/srv/orbit/traefik-default/.orbit/route-publication", route.Id, "previous.yaml")
		if string(runtime.files[backup]) != string(externalBody) {
			t.Fatalf("previous.yaml = %q, want %q", runtime.files[backup], externalBody)
		}
	})

	t.Run("rollback restores externally modified disk content", func(t *testing.T) {
		runtime := newRouteRuntimeFake()
		runtime.autoAPI, runtime.reloadRequired = true, true
		runtime.physicalBase = "D:/orbit/traefik-default"
		m := newRouteManager(routeTargetResolver{}, runtime, testRouteTimeouts(), func() bool { return false })
		route := publicationTestRoute("api")
		publishTestRoute(t, m, route)

		// Valid YAML on disk that differs from Orbit's recorded fingerprint.
		modifiedRoute := route
		modifiedRoute.Domain = "external-override.example.test"
		externalBody := []byte(strings.ReplaceAll(string(runtime.files[activeTestPath(route.Name)]), route.Domain, modifiedRoute.Domain))
		runtime.files[activeTestPath(route.Name)] = externalBody
		runtime.loadedFiles[activeTestPath(route.Name)] = externalBody

		runtime.reloadFailures = map[int]error{runtime.reloadAttempts + 1: errors.New("reload denied")}
		route.Domain = "orbit-new.example.test"
		result, err := m.PublishRoute(context.Background(), "project-1", testGateway(), route, testPublicationFingerprint(t, m, route.Id), true)
		if err == nil || result.Recovery != "restored" || result.FileCommit != "restored" {
			t.Fatalf("expected rollback restoration, got result=%+v err=%v", result, err)
		}
		if string(runtime.files[activeTestPath(route.Name)]) != string(externalBody) {
			t.Fatalf("rollback did not restore actual disk content: got %s", runtime.files[activeTestPath(route.Name)])
		}
	})

	t.Run("still refuses unregistered or another route file even when forceOverwrite=true", func(t *testing.T) {
		runtime := newRouteRuntimeFake()
		runtime.autoAPI = true
		m := newRouteManager(routeTargetResolver{}, runtime, testRouteTimeouts(), func() bool { return false })

		unregistered := publicationTestRoute("unregistered")
		runtime.files[activeTestPath(unregistered.Name)] = []byte("unowned content")
		if _, err := m.PublishRoute(context.Background(), "project-1", testGateway(), unregistered, "", true); !apperror.IsKind(err, apperror.KindConflict) {
			t.Fatalf("expected conflict for unregistered file, got %v", err)
		}
		if string(runtime.files[activeTestPath(unregistered.Name)]) != "unowned content" {
			t.Fatal("forceOverwrite overwrote unregistered file")
		}
	})
}
