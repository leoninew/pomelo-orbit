import type { ArtifactListParams, ArtifactStorageType } from '@/api/artifact/artifact';
import type { ArtifactResp } from '@/gen/proto/orbit/v1/pipeline_run/artifact';

export type ArtifactStorageFilter = '' | ArtifactStorageType;

export interface ArtifactFilterState {
  storage_type: ArtifactStorageFilter;
  artifact_registry_id: string;
  repository_id: string;
  search: string;
}

export type ArtifactStorageDisplay =
  | { kind: 'local' }
  | { kind: 'registry'; registryId: string; registryName: string }
  | { kind: 'deleted_registry'; registryName: string };

export const ARTIFACT_STORAGE_TYPE_OPTIONS: { value: ArtifactStorageType; label: string }[] = [
  { value: 'registry', label: '远程仓库' },
  { value: 'local', label: '本地镜像' },
];

export function createDefaultArtifactFilter(): ArtifactFilterState {
  return {
    storage_type: '',
    artifact_registry_id: '',
    repository_id: '',
    search: '',
  };
}

export function resolveArtifactStorageDisplay(
  artifact: Pick<ArtifactResp, 'storage_type' | 'artifact_registry_id' | 'artifact_registry_name'>
): ArtifactStorageDisplay {
  if (artifact.storage_type === 'local') {
    return { kind: 'local' };
  }
  if (artifact.artifact_registry_id) {
    return {
      kind: 'registry',
      registryId: artifact.artifact_registry_id,
      registryName: artifact.artifact_registry_name,
    };
  }
  return {
    kind: 'deleted_registry',
    registryName: artifact.artifact_registry_name,
  };
}

export function isRegistryFilterDisabled(storageType: ArtifactStorageFilter): boolean {
  return storageType === 'local';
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
