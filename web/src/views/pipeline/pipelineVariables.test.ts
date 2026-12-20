import { describe, expect, it } from 'vitest';
import type { VariableResp } from '@/gen/proto/orbit/v1/common/common';
import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
import type { PipelineStageNodeResp } from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';
import i18n from '@/i18n';
import {
  canPipelineBindApplication,
  formatOriginalVariableHint,
  pipelineConfigurationRequests,
  pipelineVariableRequestsWith,
  validateStageSortOrder,
  variableScopeKey,
} from './pipelineVariables';

function sampleStageNode(overrides: Partial<PipelineStageNodeResp> = {}): PipelineStageNodeResp {
  return {
    id: 'stage-1',
    node_type: 'stage',
    pipeline_id: 'pipe-1',
    name: 'Build',
    image: 'golang:1.25',
    script: '',
    artifacts: [],
    depends_on: [],
    sort_order: 1,
    description: '',
    source_template_stage_id: 'tpl-stage-1',
    source_template_stage_name: 'Build',
    source_template_stage_description: '',
    source_template_stage_version: 1,
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    ...overrides,
  };
}

function samplePipeline(overrides: Partial<PipelineResp> = {}): PipelineResp {
  return {
    id: 'pipe-1',
    kind: 'application',
    name: 'App CI',
    description: '',
    stage_nodes: [],
    variables: [],
    version: 1,
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    ...overrides,
  };
}

describe('pipelineVariables', () => {
  it('disallows binding application when pipeline is template, already bound, or produces docker_image', () => {
    expect(canPipelineBindApplication(samplePipeline())).toBe(true);
    expect(canPipelineBindApplication(samplePipeline({ kind: 'template' }))).toBe(false);
    expect(canPipelineBindApplication(samplePipeline({ application_id: 'app-1' }))).toBe(false);
    expect(
      canPipelineBindApplication(
        samplePipeline({
          stage_nodes: [
            sampleStageNode({
              artifacts: [
                {
                  name: 'app-image',
                  collector: 'docker_image',
                  reference: 'app:latest',
                  command: '',
                  format: '',
                },
              ],
            }),
          ],
        })
      )
    ).toBe(false);
  });

  it('validates stage sort order as a non-negative safe integer', () => {
    expect(validateStageSortOrder('0')).toEqual({ valid: true, value: 0, error: '' });
    expect(validateStageSortOrder(3)).toEqual({ valid: true, value: 3, error: '' });
    expect(validateStageSortOrder('')).toMatchObject({ valid: false });
    expect(validateStageSortOrder('-1')).toMatchObject({ valid: false });
    expect(validateStageSortOrder('1.5')).toMatchObject({ valid: false });
  });

  it('extracts editable variable configurations and replaces or removes by scope key', () => {
    const vars: VariableResp[] = [
      {
        name: 'APP_ENV',
        kind: 'custom',
        scope: 'global',
        editable: true,
        configuration: {
          description: 'env',
          default: undefined,
          value: 'prod',
          secret: false,
          editable: true,
        },
        stage_override: undefined,
        global_configuration: undefined,
        stage_binding: undefined,
        template_configuration: undefined,
      },
      {
        name: 'STAGE_FLAG',
        kind: 'custom',
        scope: 'stage',
        editable: true,
        stage_binding: { stage_id: 'stage-1', stage_name: 'Build' },
        configuration: {
          description: 'default',
          default: 'off',
          value: 'off',
          secret: false,
          editable: false,
        },
        stage_override: {
          description: 'override',
          default: undefined,
          value: 'on',
          secret: false,
          editable: true,
        },
        global_configuration: undefined,
        template_configuration: undefined,
      },
    ];

    const requests = pipelineConfigurationRequests(vars);
    expect(requests).toHaveLength(2);
    expect(requests.map((item) => [item.name, item.stage_id, item.value])).toEqual([
      ['APP_ENV', '', 'prod'],
      ['STAGE_FLAG', 'stage-1', 'on'],
    ]);

    const first = vars[0];
    if (!first) {
      throw new Error('Expected variable');
    }
    const removed = pipelineVariableRequestsWith(requests, undefined, variableScopeKey(first));
    expect(removed).toHaveLength(1);
    expect(removed[0]?.name).toBe('STAGE_FLAG');
    const second = vars[1];
    if (!second) {
      throw new Error('Expected second variable');
    }
    expect(formatOriginalVariableHint(second, i18n.global.t)).toContain('off');
  });
});
