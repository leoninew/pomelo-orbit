import type {
  ArtifactArchiveBindingReq,
  ArtifactConfigResp,
} from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';

export function archiveRows(artifacts: ArtifactConfigResp[]): ArtifactArchiveBindingReq[] {
  return artifacts
    .filter((artifact) => artifact.collector === 'docker_image')
    .map((artifact) => ({
      artifact_name: artifact.name,
      registry_id: artifact.registry_id ?? '',
      image_name: artifact.image_name ?? '',
    }));
}

const imagePath =
  /^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*(?:\/[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*)*$/;

export function archiveUpdate(rows: ArtifactArchiveBindingReq[], original: ArtifactConfigResp[]) {
  const errors = rows.map((row) =>
    row.registry_id && !imagePath.test(row.image_name.trim())
      ? '请输入小写镜像名，不含仓库地址、tag 或 digest'
      : ''
  );
  const items = rows
    .filter((row) => row.registry_id)
    .map((row) => ({ ...row, image_name: row.image_name.trim() }));
  const previous = archiveRows(original).filter((row) => row.registry_id);
  const unchanged =
    items.length === previous.length &&
    items.every(
      (row, index) =>
        row.artifact_name === previous[index].artifact_name &&
        row.registry_id === previous[index].registry_id &&
        row.image_name === previous[index].image_name
    );
  return { errors, bindings: unchanged ? undefined : { items } };
}
