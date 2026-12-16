import { describe, expect, it } from 'vitest';
import {
  activeVariableConfiguration,
  editableVariableConfiguration,
  effectiveVariableValue,
  formatVariableValue,
  variableOverrideState,
} from './variableDeclaration';

describe('effectiveVariableValue', () => {
  it('uses the default when the current value is blank', () => {
    expect(effectiveVariableValue({ value: '  ', default: 'default-value' })).toBe('default-value');
  });

  it('keeps the current value when it is set', () => {
    expect(effectiveVariableValue({ value: 'current-value', default: 'default-value' })).toBe(
      'current-value'
    );
  });

  it('returns undefined when no configuration is supplied', () => {
    expect(effectiveVariableValue()).toBeUndefined();
  });
});

describe('variableOverrideState', () => {
  it('prefers stage override over script default for active and editable configs', () => {
    const variable = {
      editable: true,
      scope: 'stage',
      configuration: {
        description: '',
        default: '.',
        value: undefined,
        secret: false,
        editable: false,
      },
      stage_override: {
        description: '',
        default: undefined,
        value: 'web',
        secret: false,
        editable: true,
      },
    };

    expect(editableVariableConfiguration(variable)).toBe(variable.stage_override);
    expect(activeVariableConfiguration(variable)).toBe(variable.stage_override);
    expect(variableOverrideState(variable)).toEqual({
      status: 'overridden',
      original: { source: 'stage_default', configuration: variable.configuration },
    });
  });

  it('prefers global value as original when stage override replaces a global variable', () => {
    const variable = {
      editable: true,
      scope: 'stage',
      configuration: {
        description: '',
        default: '.',
        value: undefined,
        secret: false,
        editable: false,
      },
      global_configuration: {
        description: '',
        default: undefined,
        value: 'shared',
        secret: false,
        editable: true,
      },
      stage_override: {
        description: '',
        default: undefined,
        value: 'frontend',
        secret: false,
        editable: true,
      },
    };

    expect(variableOverrideState(variable)).toEqual({
      status: 'overridden',
      original: { source: 'global', configuration: variable.global_configuration },
    });
  });

  it('marks stage variable as inherited_global when global shadows script default', () => {
    const variable = {
      editable: true,
      scope: 'stage',
      configuration: {
        description: '',
        default: '.',
        value: undefined,
        secret: false,
        editable: false,
      },
      global_configuration: {
        description: '',
        default: undefined,
        value: 'shared',
        secret: false,
        editable: true,
      },
    };

    expect(activeVariableConfiguration(variable)).toBe(variable.global_configuration);
    expect(variableOverrideState(variable)).toEqual({
      status: 'inherited_global',
      original: { source: 'stage_default', configuration: variable.configuration },
    });
  });

  it('detects template modifications on global and stage variables and ignores unchanged or immutable ones', () => {
    const modifiedGlobal = {
      editable: true,
      scope: 'global',
      configuration: {
        description: '',
        default: undefined,
        value: 'v2',
        secret: false,
        editable: true,
      },
      template_configuration: {
        description: '',
        default: undefined,
        value: 'v1',
        secret: false,
        editable: false,
      },
    };
    expect(variableOverrideState(modifiedGlobal)).toEqual({
      status: 'modified',
      original: { source: 'template', configuration: modifiedGlobal.template_configuration },
    });

    const unchangedGlobal = {
      editable: true,
      scope: 'global',
      configuration: {
        description: '',
        default: undefined,
        value: 'v1',
        secret: false,
        editable: true,
      },
      template_configuration: {
        description: '',
        default: undefined,
        value: 'v1',
        secret: false,
        editable: false,
      },
    };
    expect(variableOverrideState(unchangedGlobal)).toEqual({ status: 'none' });

    const immutable = {
      editable: false,
      scope: 'global',
      configuration: {
        description: '',
        default: undefined,
        value: 'demo',
        secret: false,
        editable: false,
      },
      template_configuration: {
        description: '',
        default: undefined,
        value: 'other',
        secret: false,
        editable: false,
      },
    };
    expect(variableOverrideState(immutable)).toEqual({ status: 'none' });
  });

  it('masks secret values when formatting display text', () => {
    expect(
      formatVariableValue({ value: 'top-secret', default: undefined, secret: true }, '已设置')
    ).toBe('已设置');
  });
});
