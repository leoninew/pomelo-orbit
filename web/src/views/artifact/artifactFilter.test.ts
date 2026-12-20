import { describe, expect, it } from 'vitest';
import {
  applyRegistryFilter,
  applyStorageTypeFilter,
  ARTIFACT_STORAGE_TYPE_OPTIONS,
  createDefaultArtifactFilter,
  toArtifactListFilterParams,
} from './artifactFilter';

describe('artifact filter helpers', () => {
  it('clears registry filter when switching storage_type to local', () => {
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

    const fromRegistry = applyRegistryFilter(
      { ...createDefaultArtifactFilter(), storage_type: 'registry' },
      'reg-3'
    );
    expect(fromRegistry.storage_type).toBe('registry');
    expect(fromRegistry.artifact_registry_id).toBe('reg-3');
  });

  it('omits storage_type by default so all image artifacts are queried', () => {
    expect(ARTIFACT_STORAGE_TYPE_OPTIONS).toEqual([
      { value: 'registry', labelKey: 'artifact.storageTypes.registry' },
      { value: 'local', labelKey: 'artifact.storageTypes.local' },
    ]);
    expect(toArtifactListFilterParams(createDefaultArtifactFilter())).toEqual({
      storage_type: undefined,
      artifact_registry_id: undefined,
      repository_id: undefined,
      search: undefined,
    });
  });
});
