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
  { value: 'latest', labelKey: 'pipeline.versionStrategy.latest' },
  { value: 'fixed', labelKey: 'pipeline.versionStrategy.fixed' },
] as const;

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
    return { valid: false, error: 'pipeline.validation.sortOrderRequired' };
  }
  const parsed = Number(raw);
  if (!Number.isSafeInteger(parsed) || parsed < 0) {
    return { valid: false, error: 'pipeline.validation.sortOrderInvalid' };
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

export function formatOriginalVariableHint(
  variable: VariableResp,
  t: (key: string, params?: Record<string, unknown>) => string = (key) => key
): string {
  const { original } = variableOverrideState(variable);
  const secretSet = t('variableDeclaration.secretSet');
  if (original) {
    const text = formatVariableValue(original.configuration, secretSet);
    if (!text) {
      return '';
    }
    const labelKey =
      original.source === 'template'
        ? 'variableDeclaration.originalTemplate'
        : original.source === 'global'
          ? 'variableDeclaration.originalGlobal'
          : 'variableDeclaration.originalDefault';
    return t('pipeline.variableDialog.originalHint', { label: t(labelKey), value: text });
  }
  if (variable.scope === 'stage' && !variable.stage_override) {
    const base = activeVariableConfiguration(variable);
    const text = formatVariableValue(base, secretSet);
    if (!text) {
      return '';
    }
    const labelKey =
      variable.global_configuration && base === variable.global_configuration
        ? 'variableDeclaration.originalGlobal'
        : 'variableDeclaration.originalDefault';
    return t('pipeline.variableDialog.originalHint', { label: t(labelKey), value: text });
  }
  return '';
}
