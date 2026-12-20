import { beforeEach, describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { pipelineApi } from './pipeline';

vi.mock('@/utils/request', () => ({
  default: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
}));

describe('pipelineApi', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('sends project_id and query params for list and get endpoints', async () => {
    await pipelineApi.list('proj-1', { page: 2, per_page: 20, search: 'ci', kind: 'template' });
    expect(request.get).toHaveBeenCalledWith('/api/pipeline', {
      params: { project_id: 'proj-1', page: 2, per_page: 20, search: 'ci', kind: 'template' },
    });

    await pipelineApi.get('proj-1', 'pipe-1');
    expect(request.get).toHaveBeenCalledWith('/api/pipeline/pipe-1', {
      params: { project_id: 'proj-1' },
    });

    await pipelineApi.getSnapshot('proj-1', 'snap-1');
    expect(request.get).toHaveBeenCalledWith('/api/pipeline/snapshot/snap-1', {
      params: { project_id: 'proj-1' },
    });
  });

  it('sends payload and project_id for write and stage template endpoints', async () => {
    await pipelineApi.instantiate('proj-1', 'tpl-1', {
      name: 'App CI',
      description: '',
      repository_id: 'repo-1',
      artifact_bindings: [],
    });
    expect(request.post).toHaveBeenCalledWith(
      '/api/pipeline/tpl-1/instantiate',
      {
        name: 'App CI',
        description: '',
        repository_id: 'repo-1',
        artifact_bindings: [],
      },
      { params: { project_id: 'proj-1' } }
    );

    await pipelineApi.previewStageTemplateUpdate('proj-1', 'pipe-1', 'stage-1');
    expect(request.get).toHaveBeenCalledWith(
      '/api/pipeline/pipe-1/stage/stage-1/template-update-preview',
      { params: { project_id: 'proj-1' } }
    );

    await pipelineApi.updateStageTemplate('proj-1', 'pipe-1', 'stage-1', {
      expected_source_template_stage_version: 1,
      target_template_stage_version: 2,
    });
    expect(request.post).toHaveBeenCalledWith(
      '/api/pipeline/pipe-1/stage/stage-1/template-update',
      {
        expected_source_template_stage_version: 1,
        target_template_stage_version: 2,
      },
      { params: { project_id: 'proj-1' } }
    );

    const controller = new AbortController();
    await pipelineApi.get('proj-1', 'pipe/1', controller.signal);
    expect(request.get).toHaveBeenLastCalledWith('/api/pipeline/pipe%2F1', {
      params: { project_id: 'proj-1' },
      signal: controller.signal,
    });
  });
});
