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

  it('queries outputs and registry artifacts for a pipeline run', async () => {
    await pipelineRunApi.listOutputs('project-1', 'run-42');
    expect(request.get).toHaveBeenCalledWith('/api/pipeline-run/run-42/output', {
      params: { project_id: 'project-1' },
    });
  });
});
