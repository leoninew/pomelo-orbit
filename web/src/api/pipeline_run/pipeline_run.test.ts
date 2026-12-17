import { beforeEach, describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { pipelineRunApi } from './pipeline_run';

vi.mock('@/utils/request', () => ({
  default: { get: vi.fn(), post: vi.fn(), delete: vi.fn() },
}));

describe('pipeline run API', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('calls list, get, and listOutputs with search and optional AbortSignal config', async () => {
    const controller = new AbortController();

    await pipelineRunApi.list(
      'project-1',
      { page: 2, per_page: 20, repository_id: 'repo-1', search: 'orders' },
      { signal: controller.signal }
    );
    expect(request.get).toHaveBeenCalledWith('/api/pipeline-run', {
      signal: controller.signal,
      params: {
        project_id: 'project-1',
        page: 2,
        per_page: 20,
        repository_id: 'repo-1',
        search: 'orders',
      },
    });

    await pipelineRunApi.get('project-1', 'run-42', { signal: controller.signal });
    expect(request.get).toHaveBeenCalledWith('/api/pipeline-run/run-42', {
      signal: controller.signal,
      params: { project_id: 'project-1' },
    });

    await pipelineRunApi.listOutputs('project-1', 'run-42', { signal: controller.signal });
    expect(request.get).toHaveBeenCalledWith('/api/pipeline-run/run-42/output', {
      signal: controller.signal,
      params: { project_id: 'project-1' },
    });
  });

  it('calls trigger, retry, cancel, and delete with project_id', async () => {
    await pipelineRunApi.trigger('project-1', 'pipe-1', { repository_ref: 'main' });
    expect(request.post).toHaveBeenCalledWith(
      '/api/pipeline/pipe-1/trigger',
      { repository_ref: 'main' },
      { params: { project_id: 'project-1' } }
    );

    await pipelineRunApi.retry('project-1', 'run-42', {});
    expect(request.post).toHaveBeenCalledWith(
      '/api/pipeline-run/run-42/retry',
      {},
      { params: { project_id: 'project-1' } }
    );

    await pipelineRunApi.cancel('project-1', 'run-42', {});
    expect(request.post).toHaveBeenCalledWith(
      '/api/pipeline-run/run-42/cancel',
      {},
      { params: { project_id: 'project-1' } }
    );

    await pipelineRunApi.delete('project-1', 'run-42');
    expect(request.delete).toHaveBeenCalledWith('/api/pipeline-run/run-42', {
      params: { project_id: 'project-1' },
    });
  });
});
