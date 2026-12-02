import { describe, expect, it, vi } from 'vitest';
import request from '@/utils/request';
import { artifactRegistryApi } from './artifactRegistry';

vi.mock('@/utils/request', () => ({
  default: { get: vi.fn(), put: vi.fn() },
}));

describe('artifact registry API', () => {
  it('sends project context and pagination to the global registry endpoint', async () => {
    await artifactRegistryApi.list('project-1', { page: 2, per_page: 20, search: 'images' });
    expect(request.get).toHaveBeenCalledWith('/api/ci/artifact-registry', {
      params: { project_id: 'project-1', page: 2, per_page: 20, search: 'images' },
    });
  });

  it('sends the credential reference without secrets and preserves namespace clearing', async () => {
    const input = { credential_id: 'credential-test-id', namespace: '' };
    await artifactRegistryApi.update('project-1', 'registry-1', input);
    expect(request.put).toHaveBeenCalledWith('/api/ci/artifact-registry/registry-1', input, {
      params: { project_id: 'project-1' },
    });
  });
});
