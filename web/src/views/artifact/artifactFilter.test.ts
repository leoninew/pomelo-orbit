import { describe, expect, it } from 'vitest';
import {
  applyRegistryFilter,
  applyStorageTypeFilter,
  createDefaultArtifactFilter,
  isRegistryFilterDisabled,
  resolveArtifactStorageDisplay,
  toArtifactListFilterParams,
} from './artifactFilter';

describe('artifact storage display and filter helpers', () => {
  it('resolves local, active registry, and deleted registry display states', () => {
    expect(
      resolveArtifactStorageDisplay({
        storage_type: 'local',
        artifact_registry_id: undefined,
        artifact_registry_name: '',
      })
    ).toEqual({ kind: 'local' });

    expect(
      resolveArtifactStorageDisplay({
        storage_type: 'registry',
        artifact_registry_id: 'reg-1',
        artifact_registry_name: 'Harbor Prod',
      })
    ).toEqual({
      kind: 'registry',
      registryId: 'reg-1',
      registryName: 'Harbor Prod',
    });

    expect(
      resolveArtifactStorageDisplay({
        storage_type: 'registry',
        artifact_registry_id: undefined,
        artifact_registry_name: 'Legacy Registry',
      })
    ).toEqual({
      kind: 'deleted_registry',
      registryName: 'Legacy Registry',
    });
  });

  it('clears and disables registry filter when switching storage_type to local', () => {
    const initial = {
      ...createDefaultArtifactFilter(),
      storage_type: 'registry' as const,
      artifact_registry_id: 'reg-1',
      repository_id: 'repo-1',
      search: '  orders  ',
    };

    const next = applyStorageTypeFilter(initial, 'local');
    expect(next).toEqual({
      storage_type: 'local',
      artifact_registry_id: '',
      repository_id: 'repo-1',
      search: '  orders  ',
    });
    expect(isRegistryFilterDisabled(next.storage_type)).toBe(true);
    expect(toArtifactListFilterParams(next)).toEqual({
      storage_type: 'local',
      artifact_registry_id: undefined,
      repository_id: 'repo-1',
      search: 'orders',
    });
  });

  it('resets local storage_type when selecting a specific registry and keeps registry filter otherwise', () => {
    const fromLocal = applyRegistryFilter(
      { ...createDefaultArtifactFilter(), storage_type: 'local' },
      'reg-2'
    );
    expect(fromLocal.storage_type).toBe('');
    expect(fromLocal.artifact_registry_id).toBe('reg-2');
    expect(isRegistryFilterDisabled(fromLocal.storage_type)).toBe(false);

    const fromRegistry = applyRegistryFilter(
      { ...createDefaultArtifactFilter(), storage_type: 'registry' },
      'reg-3'
    );
    expect(fromRegistry.storage_type).toBe('registry');
    expect(fromRegistry.artifact_registry_id).toBe('reg-3');
  });

  it('omits storage_type by default so all image artifacts are queried', () => {
    expect(toArtifactListFilterParams(createDefaultArtifactFilter())).toEqual({
      storage_type: undefined,
      artifact_registry_id: undefined,
      repository_id: undefined,
      search: undefined,
    });
  });
});
