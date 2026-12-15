import { beforeEach, describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { artifactApi } from './artifact';

vi.mock('@/utils/request', () => ({
  default: { get: vi.fn() },
}));

describe('artifact API', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('queries registry artifacts with project scope and filters', async () => {
    await artifactApi.list('project-1', {
      artifact_registry_id: 'reg-1',
      repository_id: 'repo-1',
      pipeline_id: 'pipe-1',
      image_name: 'orders-api',
      search: 'run-01',
      page: 2,
      per_page: 20,
    });
    expect(request.get).toHaveBeenCalledWith('/api/ci/artifact', {
      params: {
        project_id: 'project-1',
        artifact_registry_id: 'reg-1',
        repository_id: 'repo-1',
        pipeline_id: 'pipe-1',
        image_name: 'orders-api',
        search: 'run-01',
        page: 2,
        per_page: 20,
      },
    });
  });

  it('fetches a single registry artifact by id within the project', async () => {
    await artifactApi.get('project-1', 'artifact-1');
    expect(request.get).toHaveBeenCalledWith('/api/ci/artifact/artifact-1', {
      params: { project_id: 'project-1' },
    });
  });
});
