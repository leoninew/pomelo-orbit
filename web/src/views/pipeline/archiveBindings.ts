import type {
  ArtifactArchiveBindingListReq,
  ArtifactArchiveBindingReq,
  ArtifactConfigResp,
} from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';

export function stageArchiveBindings(
  artifacts: ArtifactConfigResp[],
  artifactName: string,
  binding?: Pick<ArtifactArchiveBindingReq, 'registry_id' | 'image_name'>
): ArtifactArchiveBindingListReq {
  const items = artifacts.flatMap((artifact) => {
    if (artifact.collector !== 'docker_image') {
      return [];
    }
    if (artifact.name === artifactName) {
      return binding ? [{ artifact_name: artifactName, ...binding }] : [];
    }
    if (artifact.registry_id === undefined || artifact.image_name === undefined) {
      return [];
    }
    return [
      {
        artifact_name: artifact.name,
        registry_id: artifact.registry_id,
        image_name: artifact.image_name,
      },
    ];
  });
  return { items };
}

const imagePath =
  /^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*(?:\/[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*)*$/;

export function archiveImageNameError(imageName: string): string {
  if (!imageName) {
    return 'pipeline.archive.imageNameRequired';
  }
  if (imageName.length > 255) {
    return 'pipeline.archive.imageNameTooLong';
  }
  return imagePath.test(imageName) ? '' : 'pipeline.archive.imageNameInvalid';
}

export function archiveImageRef(
  host: string,
  namespace: string | undefined,
  imageName: string,
  tag: string
): string {
  let registryHost = host.toLowerCase();
  if (registryHost === 'index.docker.io') {
    registryHost = 'docker.io';
  }
  let path = namespace ? `${namespace}/${imageName}` : imageName;
  if (registryHost === 'docker.io' && !path.includes('/')) {
    path = `library/${path}`;
  }
  return `${registryHost}/${path}:${tag}`;
}
