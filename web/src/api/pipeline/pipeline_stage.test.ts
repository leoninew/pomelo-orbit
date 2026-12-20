import { beforeEach, describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { pipelineStageApi } from './pipeline_stage';

vi.mock('@/utils/request', () => ({
  default: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
}));

describe('pipelineStageApi', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('calls singular /api/pipeline-stage endpoints with project_id', async () => {
    await pipelineStageApi.list('proj-1', { page: 1, per_page: 20, search: 'build' });
    expect(request.get).toHaveBeenCalledWith('/api/pipeline-stage', {
      params: { project_id: 'proj-1', page: 1, per_page: 20, search: 'build' },
    });

    await pipelineStageApi.get('proj-1', 'stage-1');
    expect(request.get).toHaveBeenCalledWith('/api/pipeline-stage/stage-1', {
      params: { project_id: 'proj-1' },
    });

    await pipelineStageApi.create('proj-1', {
      name: 'Build',
      image: 'golang:1.25',
      script: '',
      description: '',
      artifacts: [],
    });
    expect(request.post).toHaveBeenCalledWith(
      '/api/pipeline-stage',
      {
        name: 'Build',
        image: 'golang:1.25',
        script: '',
        description: '',
        artifacts: [],
      },
      { params: { project_id: 'proj-1' } }
    );

    await pipelineStageApi.update('proj-1', 'stage-1', { name: 'Build v2' });
    expect(request.put).toHaveBeenCalledWith(
      '/api/pipeline-stage/stage-1',
      { name: 'Build v2' },
      { params: { project_id: 'proj-1' } }
    );

    await pipelineStageApi.delete('proj-1', 'stage-1');
    expect(request.delete).toHaveBeenCalledWith('/api/pipeline-stage/stage-1', {
      params: { project_id: 'proj-1' },
    });

    const controller = new AbortController();
    await pipelineStageApi.get('proj-1', 'stage/1', controller.signal);
    expect(request.get).toHaveBeenLastCalledWith('/api/pipeline-stage/stage%2F1', {
      params: { project_id: 'proj-1' },
      signal: controller.signal,
    });
  });
});
