import { describe, expect, it } from 'vitest';
import type { PipelineSnapshotResp } from '@/gen/proto/orbit/v1/pipeline/snapshot';
import { ApiError } from '@/utils/api-error';
import { filterSnapshotStages, isTerminalPipelineRunPollError } from './pipelineRunDetail';

function sampleStages(): PipelineSnapshotResp['stages_snapshot'] {
  return [
    {
      id: 'stage-1',
      name: 'Build',
      image: 'golang:1.25',
      script: '',
      depends_on: [],
      sort_order: 1,
      description: '',
      artifacts: [],
    },
  ];
}

describe('pipelineRunDetail helpers', () => {
  it('identifies terminal poll errors and filters snapshot stages locally', () => {
    expect(isTerminalPipelineRunPollError(new ApiError('Not Found', 404))).toBe(true);
    expect(isTerminalPipelineRunPollError(new ApiError('Forbidden', 403))).toBe(true);
    expect(isTerminalPipelineRunPollError(new ApiError('Bad Gateway', 502))).toBe(false);
    expect(filterSnapshotStages(sampleStages(), 'golang')).toHaveLength(1);
    expect(filterSnapshotStages(sampleStages(), 'missing')).toHaveLength(0);
  });
});
