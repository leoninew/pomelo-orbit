import { describe, expect, it } from 'vitest';
import type {
  ArtifactResp,
  PipelineRunOutputResp,
} from '@/gen/proto/orbit/v1/pipeline_run/artifact';
import { artifactOutput, filterRunArtifacts, filterRunOutputs } from './artifactOutput';

describe('artifact output helpers', () => {
  const sampleOutput = {
    image_ref: 'local/orders:run-01EXAMPLE',
    location: 'reports/build.json',
    value: 'build succeeded',
  };

  it.each([
    ['docker_image', sampleOutput.image_ref],
    ['file', sampleOutput.location],
    ['command', sampleOutput.value],
  ])('uses the output of the %s collector', (collector, output) => {
    expect(artifactOutput({ ...sampleOutput, collector })).toBe(output);
  });

  it('filters registry artifacts by image, tag, registry, stage, and name', () => {
    const artifacts: ArtifactResp[] = [
      {
        id: 'art-1',
        project_id: 'proj-1',
        artifact_registry_id: 'reg-1',
        artifact_registry_name: 'Harbor Prod',
        registry_host: 'harbor.example.com',
        registry_namespace: 'team',
        image_name: 'orders-api',
        tag: 'run-01',
        image_ref: 'harbor.example.com/team/orders-api:run-01',
        local_image_sha256: 'sha256:local1',
        name: 'app-image',
        pipeline_run_id: 'run-1',
        pipeline_run_exists: true,
        repository_id: 'repo-1',
        repository_name: 'orders',
        pipeline_id: 'pipe-1',
        pipeline_name: 'build-orders',
        pipeline_stage_id: 'stage-1',
        stage_name: 'build',
        created_at: '2026-12-15T00:00:00Z',
      },
      {
        id: 'art-2',
        project_id: 'proj-1',
        artifact_registry_name: 'Legacy Registry',
        registry_host: 'old.example.com',
        registry_namespace: '',
        image_name: 'worker',
        tag: 'run-02',
        image_ref: 'old.example.com/worker:run-02',
        local_image_sha256: 'sha256:local2',
        name: 'worker-image',
        pipeline_run_id: 'run-1',
        pipeline_run_exists: true,
        repository_id: 'repo-1',
        repository_name: 'orders',
        pipeline_id: 'pipe-1',
        pipeline_name: 'build-orders',
        pipeline_stage_id: 'stage-2',
        stage_name: 'package',
        created_at: '2026-12-15T00:01:00Z',
      },
    ];

    expect(filterRunArtifacts(artifacts, 'harbor').map((item) => item.id)).toEqual(['art-1']);
    expect(filterRunArtifacts(artifacts, 'run-02').map((item) => item.id)).toEqual(['art-2']);
    expect(filterRunArtifacts(artifacts, '  ').length).toBe(2);
  });

  it('filters pipeline run outputs by stage, name, collector, and output value', () => {
    const outputs: PipelineRunOutputResp[] = [
      {
        id: 'out-1',
        pipeline_run_id: 'run-1',
        repository_id: 'repo-1',
        repository_name: 'orders',
        pipeline_id: 'pipe-1',
        pipeline_name: 'build-orders',
        pipeline_stage_id: 'stage-1',
        stage_name: 'checkout',
        collector: 'command',
        name: 'git_object_id',
        value: 'abcdef123456',
        created_at: '2026-12-15T00:00:00Z',
      },
      {
        id: 'out-2',
        pipeline_run_id: 'run-1',
        repository_id: 'repo-1',
        repository_name: 'orders',
        pipeline_id: 'pipe-1',
        pipeline_name: 'build-orders',
        pipeline_stage_id: 'stage-2',
        stage_name: 'build',
        collector: 'docker_image',
        name: 'local-preview',
        image_ref: 'orders-preview:run-1',
        created_at: '2026-12-15T00:01:00Z',
      },
    ];

    expect(filterRunOutputs(outputs, 'abcdef').map((item) => item.id)).toEqual(['out-1']);
    expect(filterRunOutputs(outputs, 'docker_image').map((item) => item.id)).toEqual(['out-2']);
    expect(filterRunOutputs(outputs, '').length).toBe(2);
  });
});
