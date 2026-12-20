import type { ArtifactListParams, ArtifactStorageType } from '@/api/artifact/artifact';

export type ArtifactStorageFilter = '' | ArtifactStorageType;

export interface ArtifactFilterState {
  storage_type: ArtifactStorageFilter;
  artifact_registry_id: string;
  repository_id: string;
  search: string;
}

export const ARTIFACT_STORAGE_TYPE_OPTIONS: { value: ArtifactStorageType; labelKey: string }[] = [
  { value: 'registry', labelKey: 'artifact.storageTypes.registry' },
  { value: 'local', labelKey: 'artifact.storageTypes.local' },
];

export function createDefaultArtifactFilter(): ArtifactFilterState {
  return {
    storage_type: '',
    artifact_registry_id: '',
    repository_id: '',
    search: '',
  };
}

export function applyStorageTypeFilter(
  state: ArtifactFilterState,
  storageType: ArtifactStorageFilter
): ArtifactFilterState {
  return {
    ...state,
    storage_type: storageType,
    artifact_registry_id: storageType === 'local' ? '' : state.artifact_registry_id,
  };
}

export function applyRegistryFilter(
  state: ArtifactFilterState,
  registryId: string
): ArtifactFilterState {
  return {
    ...state,
    artifact_registry_id: registryId,
    storage_type: registryId && state.storage_type === 'local' ? '' : state.storage_type,
  };
}

export function toArtifactListFilterParams(
  state: ArtifactFilterState
): Omit<ArtifactListParams, 'page' | 'per_page'> {
  return {
    storage_type: state.storage_type || undefined,
    artifact_registry_id:
      state.storage_type === 'local' ? undefined : state.artifact_registry_id || undefined,
    repository_id: state.repository_id || undefined,
    search: state.search.trim() || undefined,
  };
}
