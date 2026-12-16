import type { ArtifactResp } from '@/gen/proto/orbit/v1/pipeline_run/artifact';

export type ArtifactStorageDisplay =
  | { kind: 'local' }
  | { kind: 'registry'; registryId: string; registryName: string }
  | { kind: 'deleted_registry'; registryName: string };

export type ArtifactStorageSource = Pick<
  ArtifactResp,
  'storage_type' | 'artifact_registry_id' | 'artifact_registry_name'
>;

export function resolveArtifactStorageDisplay(
  artifact: ArtifactStorageSource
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
