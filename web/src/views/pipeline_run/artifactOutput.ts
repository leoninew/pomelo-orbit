import type {
  ArtifactResp,
  PipelineRunOutputResp,
} from '@/gen/proto/orbit/v1/pipeline_run/artifact';

export function artifactOutput(
  output: Pick<PipelineRunOutputResp, 'collector' | 'location' | 'value'>
): string | undefined {
  switch (output.collector) {
    case 'file':
      return output.location;
    case 'command':
      return output.value;
  }
}

export function filterRunArtifacts(
  artifacts: ArtifactResp[],
  search: string,
  localStorageLabel = ''
): ArtifactResp[] {
  const keyword = search.trim().toLowerCase();
  if (!keyword) {
    return artifacts;
  }
  const normalizedLocalLabel = localStorageLabel.trim().toLowerCase();
  return artifacts.filter((artifact) => {
    const storageLabel =
      artifact.storage_type === 'local'
        ? normalizedLocalLabel
        : artifact.artifact_registry_name.toLowerCase();
    return (
      artifact.name.toLowerCase().includes(keyword) ||
      artifact.stage_name.toLowerCase().includes(keyword) ||
      artifact.image_name.toLowerCase().includes(keyword) ||
      artifact.tag.toLowerCase().includes(keyword) ||
      artifact.image_ref.toLowerCase().includes(keyword) ||
      artifact.storage_type.toLowerCase().includes(keyword) ||
      (storageLabel !== '' && storageLabel.includes(keyword))
    );
  });
}

export function filterRunOutputs(
  outputs: PipelineRunOutputResp[],
  search: string
): PipelineRunOutputResp[] {
  const keyword = search.trim().toLowerCase();
  if (!keyword) {
    return outputs;
  }
  return outputs.filter((output) => {
    const value = artifactOutput(output) ?? '';
    return (
      output.name.toLowerCase().includes(keyword) ||
      output.stage_name.toLowerCase().includes(keyword) ||
      output.collector.toLowerCase().includes(keyword) ||
      value.toLowerCase().includes(keyword)
    );
  });
}
