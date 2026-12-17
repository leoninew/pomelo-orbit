import type { VariableDeclarationReq, VariableResp } from '@/gen/proto/orbit/v1/common/common';
import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
import {
  activeVariableConfiguration,
  editableVariableConfiguration,
  formatVariableValue,
  toVariableDeclarationRequest,
  variableOverrideState,
} from '@/utils/variableDeclaration';

export interface PipelineDockerArtifact {
  key: string;
  stageId: string;
  stageName: string;
  name: string;
}

export const pipelineVersionForkStrategyOptions = [
  { value: 'latest', label: '最新版本' },
  { value: 'fixed', label: '固定版本' },
];

export function dockerArtifactsFromPipeline(
  pipeline: PipelineResp | undefined
): PipelineDockerArtifact[] {
  return (pipeline?.stage_nodes || []).flatMap((stage) =>
    stage.artifacts
      .filter((artifact) => artifact.collector === 'docker_image')
      .map((artifact) => ({
        key: `${stage.id}:${artifact.name}`,
        stageId: stage.id,
        stageName: stage.name,
        name: artifact.name,
      }))
  );
}

export function canPipelineBindApplication(pipeline: PipelineResp | undefined): boolean {
  return Boolean(
    pipeline &&
    pipeline.kind === 'application' &&
    !pipeline.application_id &&
    dockerArtifactsFromPipeline(pipeline).length === 0
  );
}

export function validateStageSortOrder(value: string | number): {
  valid: boolean;
  value?: number;
  error: string;
} {
  const raw = typeof value === 'number' ? String(value) : value.trim();
  if (!raw) {
    return { valid: false, error: '请输入排序值' };
  }
  const parsed = Number(raw);
  if (!Number.isSafeInteger(parsed) || parsed < 0) {
    return { valid: false, error: '排序必须为大于等于 0 的整数' };
  }
  return { valid: true, value: parsed, error: '' };
}

export function displayVariableValue(value: unknown): string {
  return value == null ? '' : String(value);
}

export function declarationScopeKey(name: string, stageId: string): string {
  return `${name}\x00${stageId}`;
}

export function variableScopeKey(variable: VariableResp): string {
  return declarationScopeKey(variable.name, variable.stage_binding?.stage_id || '');
}

export function requestScopeKey(variable: VariableDeclarationReq): string {
  return declarationScopeKey(variable.name, variable.stage_id || '');
}

export function pipelineConfigurationRequests(variables: VariableResp[]): VariableDeclarationReq[] {
  const requests = new Map<string, VariableDeclarationReq>();
  for (const variable of variables) {
    const configuration = editableVariableConfiguration(variable);
    if (!configuration) {
      continue;
    }
    const stageId = variable.scope === 'stage' ? variable.stage_binding?.stage_id || '' : '';
    const request = toVariableDeclarationRequest({
      name: variable.name,
      description: configuration.description,
      default: configuration.default,
      value: configuration.value,
      secret: configuration.secret,
      source: 'pipeline_custom',
      editable: true,
      stage_id: stageId,
    });
    requests.set(requestScopeKey(request), request);
  }
  return [...requests.values()];
}

export function pipelineVariableRequestsWith(
  existing: VariableDeclarationReq[],
  nextVariable?: VariableDeclarationReq,
  removeScopeKey?: string
): VariableDeclarationReq[] {
  const next = existing.filter(
    (variable) =>
      requestScopeKey(variable) !== removeScopeKey &&
      (!nextVariable || requestScopeKey(variable) !== requestScopeKey(nextVariable))
  );
  return nextVariable ? [...next, nextVariable] : next;
}

export function formatOriginalVariableHint(variable: VariableResp): string {
  const { original } = variableOverrideState(variable);
  if (original) {
    const text = formatVariableValue(original.configuration, '已设置');
    if (!text) {
      return '';
    }
    const label =
      original.source === 'template'
        ? '原模板值'
        : original.source === 'global'
          ? '原全局值'
          : '原默认值';
    return `${label}：${text}`;
  }
  if (variable.scope === 'stage' && !variable.stage_override) {
    const base = activeVariableConfiguration(variable);
    const text = formatVariableValue(base, '已设置');
    if (!text) {
      return '';
    }
    const label =
      variable.global_configuration && base === variable.global_configuration
        ? '原全局值'
        : '原默认值';
    return `${label}：${text}`;
  }
  return '';
}
