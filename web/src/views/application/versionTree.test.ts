import { describe, expect, it } from 'vitest';
import type { VersionResp } from '@/gen/proto/orbit/v1/application/version';
import { resolveVersionTreeSelection } from './versionTree';

function sampleVersion(id: string): VersionResp {
  return {
    id,
    application_id: 'app-1',
    label: id,
    status: 'unpublished',
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    components: [],
    component_summary: '',
  };
}

describe('resolveVersionTreeSelection', () => {
  it('preserves an existing selection when its version is still present', () => {
    const versions = [sampleVersion('v1'), sampleVersion('v2')];
    expect(
      resolveVersionTreeSelection(versions, { versionId: 'v2', componentId: 'comp-1' })
    ).toEqual({
      versionId: 'v2',
      componentId: 'comp-1',
    });
  });

  it('falls back to the first version when the previous selection is absent and returns undefined for empty lists', () => {
    const versions = [sampleVersion('v1'), sampleVersion('v2')];
    expect(resolveVersionTreeSelection(versions, { versionId: 'deleted' })).toEqual({
      versionId: 'v1',
    });
    expect(resolveVersionTreeSelection([], { versionId: 'v1' })).toBeUndefined();
  });
});
