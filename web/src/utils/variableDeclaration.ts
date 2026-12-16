import type {
  VariableConfigurationResp,
  VariableDeclarationReq,
  VariableResp,
} from '@/gen/proto/orbit/v1/common/common';

type VariableDeclarationRequestSource = Pick<
  VariableDeclarationReq,
  'name' | 'description' | 'default' | 'value' | 'secret' | 'source' | 'editable' | 'stage_id'
>;

export type VariableOverrideStatus = 'none' | 'overridden' | 'modified' | 'inherited_global';
export type VariableOriginalSource = 'template' | 'global' | 'stage_default';

export interface VariableOverrideState {
  status: VariableOverrideStatus;
  original?: {
    source: VariableOriginalSource;
    configuration: VariableConfigurationResp;
  };
}

export function effectiveVariableValue(
  configuration?: Pick<VariableConfigurationResp, 'default' | 'value'>
) {
  const value = configuration?.value;
  if (hasVariableDisplayValue(value)) {
    return value;
  }
  const defaultValue = configuration?.default;
  if (hasVariableDisplayValue(defaultValue)) {
    return defaultValue;
  }
}

export function hasVariableDisplayValue(value: unknown) {
  if (value === null || value === undefined) {
    return false;
  }
  return typeof value !== 'string' || value.trim().length > 0;
}

export function formatVariableValue(
  configuration: Pick<VariableConfigurationResp, 'default' | 'value' | 'secret'> | undefined,
  secretLabel: string
): string {
  const value = effectiveVariableValue(configuration);
  if (!hasVariableDisplayValue(value)) {
    return '';
  }
  if (configuration?.secret) {
    return secretLabel;
  }
  return String(value);
}

export function editableVariableConfiguration(
  variable: Pick<VariableResp, 'editable' | 'configuration' | 'stage_override'>
): VariableConfigurationResp | undefined {
  if (!variable.editable) {
    return undefined;
  }
  if (variable.stage_override?.editable) {
    return variable.stage_override;
  }
  if (variable.configuration?.editable) {
    return variable.configuration;
  }
  return undefined;
}

export function activeVariableConfiguration(
  variable: Pick<VariableResp, 'configuration' | 'global_configuration' | 'stage_override'>
): VariableConfigurationResp | undefined {
  if (variable.stage_override) {
    return variable.stage_override;
  }
  if (
    variable.global_configuration &&
    (effectiveVariableValue(variable.global_configuration) !== undefined || !variable.configuration)
  ) {
    return variable.global_configuration;
  }
  return variable.configuration ?? variable.global_configuration;
}

function configurationsEqual(
  left: Pick<VariableConfigurationResp, 'default' | 'value' | 'secret'>,
  right: Pick<VariableConfigurationResp, 'default' | 'value' | 'secret'>
): boolean {
  if (Boolean(left.secret) !== Boolean(right.secret)) {
    return false;
  }
  const leftValue = effectiveVariableValue(left);
  const rightValue = effectiveVariableValue(right);
  return (
    (leftValue == null ? '' : String(leftValue)) === (rightValue == null ? '' : String(rightValue))
  );
}

function stageFallbackOriginal(
  variable: Pick<VariableResp, 'configuration' | 'global_configuration'>
): VariableOverrideState['original'] {
  if (
    variable.global_configuration &&
    effectiveVariableValue(variable.global_configuration) !== undefined
  ) {
    return { source: 'global', configuration: variable.global_configuration };
  }
  if (
    variable.configuration &&
    !variable.configuration.editable &&
    effectiveVariableValue(variable.configuration) !== undefined
  ) {
    return { source: 'stage_default', configuration: variable.configuration };
  }
  return undefined;
}

export function variableOverrideState(
  variable: Pick<
    VariableResp,
    | 'editable'
    | 'scope'
    | 'configuration'
    | 'global_configuration'
    | 'stage_override'
    | 'template_configuration'
  >
): VariableOverrideState {
  if (!variable.editable) {
    return { status: 'none' };
  }

  if (variable.scope === 'stage' && variable.stage_override?.editable) {
    if (
      variable.template_configuration &&
      !configurationsEqual(variable.stage_override, variable.template_configuration)
    ) {
      return {
        status: 'modified',
        original:
          effectiveVariableValue(variable.template_configuration) !== undefined
            ? { source: 'template', configuration: variable.template_configuration }
            : stageFallbackOriginal(variable),
      };
    }
    return {
      status: 'overridden',
      original: stageFallbackOriginal(variable),
    };
  }

  if (
    variable.scope === 'stage' &&
    !variable.stage_override &&
    variable.global_configuration &&
    effectiveVariableValue(variable.global_configuration) !== undefined &&
    variable.configuration &&
    !variable.configuration.editable &&
    effectiveVariableValue(variable.configuration) !== undefined
  ) {
    return {
      status: 'inherited_global',
      original: { source: 'stage_default', configuration: variable.configuration },
    };
  }

  if (
    variable.configuration?.editable &&
    variable.template_configuration &&
    !configurationsEqual(variable.configuration, variable.template_configuration)
  ) {
    return {
      status: 'modified',
      original:
        effectiveVariableValue(variable.template_configuration) !== undefined
          ? { source: 'template', configuration: variable.template_configuration }
          : undefined,
    };
  }

  return { status: 'none' };
}

export function toVariableDeclarationRequest(
  variable: VariableDeclarationRequestSource
): VariableDeclarationReq {
  return {
    name: variable.name,
    description: variable.description,
    default: variable.default,
    value: variable.value,
    secret: variable.secret,
    source: variable.source,
    editable: variable.editable,
    stage_id: variable.stage_id,
  };
}
