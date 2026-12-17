import { describe, expect, it } from 'vitest';
import type {
  ArtifactResp,
  PipelineRunOutputResp,
} from '@/gen/proto/orbit/v1/pipeline_run/artifact';
import { artifactOutput, filterRunArtifacts, filterRunOutputs } from './artifactOutput';

describe('artifact output helpers', () => {
  const sampleOutput = {
    location: 'reports/build.json',
    value: 'build succeeded',
  };

  it.each([
    ['file', sampleOutput.location],
    ['command', sampleOutput.value],
  ])('uses the output of the %s collector', (collector, output) => {
    expect(artifactOutput({ ...sampleOutput, collector })).toBe(output);
  });

  it('filters registry and local image artifacts by image, tag, storage, stage, and name', () => {
    const artifacts: ArtifactResp[] = [
      {
        id: 'art-1',
        project_id: 'proj-1',
        storage_type: 'registry',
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
        storage_type: 'registry',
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
      {
        id: 'art-3',
        project_id: 'proj-1',
        storage_type: 'local',
        artifact_registry_name: '',
        registry_host: '',
        registry_namespace: '',
        image_name: 'orders-preview',
        tag: 'dev',
        image_ref: 'orders-preview:dev',
        local_image_sha256: 'sha256:local3',
        name: 'preview-image',
        pipeline_run_id: 'run-1',
        pipeline_run_exists: true,
        repository_id: 'repo-1',
        repository_name: 'orders',
        pipeline_id: 'pipe-1',
        pipeline_name: 'build-orders',
        pipeline_stage_id: 'stage-3',
        stage_name: 'preview',
        created_at: '2026-12-15T00:02:00Z',
      },
    ];

    expect(filterRunArtifacts(artifacts, 'harbor').map((item) => item.id)).toEqual(['art-1']);
    expect(filterRunArtifacts(artifacts, 'run-02').map((item) => item.id)).toEqual(['art-2']);
    expect(filterRunArtifacts(artifacts, 'local').map((item) => item.id)).toEqual(['art-3']);
    expect(filterRunArtifacts(artifacts, '本地镜像', '本地镜像').map((item) => item.id)).toEqual([
      'art-3',
    ]);
    expect(
      filterRunArtifacts(artifacts, 'local image', 'Local Image').map((item) => item.id)
    ).toEqual(['art-3']);
    expect(filterRunArtifacts(artifacts, 'orders-preview').map((item) => item.id)).toEqual([
      'art-3',
    ]);
    expect(filterRunArtifacts(artifacts, '  ').length).toBe(3);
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
        stage_name: 'report',
        collector: 'file',
        name: 'build-report',
        location: 'reports/build.json',
        created_at: '2026-12-15T00:01:00Z',
      },
    ];

    expect(filterRunOutputs(outputs, 'abcdef').map((item) => item.id)).toEqual(['out-1']);
    expect(filterRunOutputs(outputs, 'reports/build.json').map((item) => item.id)).toEqual([
      'out-2',
    ]);
    expect(filterRunOutputs(outputs, '').length).toBe(2);
  });
});
