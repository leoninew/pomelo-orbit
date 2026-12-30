import type { ArtifactListParams } from '@/api/artifact/artifact';

export interface ArtifactFilterState {
  artifact_registry_id: string;
  repository_id: string;
  search: string;
}

export function createDefaultArtifactFilter(): ArtifactFilterState {
  return {
    artifact_registry_id: '',
    repository_id: '',
    search: '',
  };
}

export function applyRegistryFilter(
  state: ArtifactFilterState,
  registryId: string
): ArtifactFilterState {
  return {
    ...state,
    artifact_registry_id: registryId,
  };
}

export function toArtifactListFilterParams(
  state: ArtifactFilterState
): Omit<ArtifactListParams, 'page' | 'per_page'> {
  const repositoryId = state.repository_id || undefined;
  const search = state.search.trim() || undefined;
  if (state.artifact_registry_id) {
    return {
      scope: 'shared',
      artifact_registry_id: state.artifact_registry_id,
      repository_id: repositoryId,
      search,
    };
  }
  return {
    repository_id: repositoryId,
    search,
  };
}
