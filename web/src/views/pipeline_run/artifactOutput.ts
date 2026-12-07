import type { ArtifactResp } from '@/gen/proto/orbit/v1/pipeline_run/artifact';

export function artifactOutput(
  artifact: Pick<ArtifactResp, 'collector' | 'image_ref' | 'location' | 'value'>
): string | undefined {
  switch (artifact.collector) {
    case 'docker_image':
      return artifact.image_ref;
    case 'file':
      return artifact.location;
    case 'command':
      return artifact.value;
  }
}
