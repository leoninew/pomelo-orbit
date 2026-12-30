import { describe, expect, it } from 'vitest';
import {
  applyRegistryFilter,
  createDefaultArtifactFilter,
  toArtifactListFilterParams,
} from './artifactFilter';

describe('artifact filter helpers', () => {
  it('queries current project artifacts by default', () => {
    const state = {
      ...createDefaultArtifactFilter(),
      repository_id: 'repo-1',
      search: '  orders  ',
    };
    expect(toArtifactListFilterParams(state)).toEqual({
      repository_id: 'repo-1',
      search: 'orders',
    });
  });

  it('switches to shared scope when filtering by a specific artifact registry', () => {
    const filtered = applyRegistryFilter(
      { ...createDefaultArtifactFilter(), repository_id: 'repo-1', search: ' api ' },
      'reg-2'
    );
    expect(toArtifactListFilterParams(filtered)).toEqual({
      scope: 'shared',
      artifact_registry_id: 'reg-2',
      repository_id: 'repo-1',
      search: 'api',
    });

    const cleared = applyRegistryFilter(filtered, '');
    expect(toArtifactListFilterParams(cleared)).toEqual({
      repository_id: 'repo-1',
      search: 'api',
    });
  });
});
