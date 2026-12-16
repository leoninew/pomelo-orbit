import { describe, expect, it } from 'vitest';
import { resolveArtifactStorageDisplay } from './artifactStorage';

describe('artifact storage display helper', () => {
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
});
