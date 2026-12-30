import type {
  VersionComponentBasicUpdateReq,
  VersionComponentCreateReq,
  VersionComponentIdentityUpdateReq,
} from '@/gen/proto/orbit/v1/application/version';
import { parseGroupAdd, validComponentUser } from '@/utils/componentIdentity';
import {
  componentNamePattern,
  componentPullPolicyValues,
  componentRestartPolicyValues,
} from './constants';
import { optionalText } from './primitives';
import type {
  ComponentBasicFieldErrors,
  ComponentForm,
  ComponentFormError,
  ComponentFormValidation,
} from './types';

export function validateComponentBasicFields(
  form: Pick<ComponentForm, 'name' | 'image' | 'pull_policy' | 'restart_policy'>
): ComponentBasicFieldErrors {
  const name = form.name.trim();
  const image = form.image.trim();
  return {
    name: !name
      ? 'application.componentDetail.validation.componentNameRequired'
      : componentNamePattern.test(name)
        ? ''
        : 'application.componentDetail.validation.componentName',
    image: image ? '' : 'application.componentDetail.validation.imageRequired',
    pullPolicy: componentPullPolicyValues.includes(form.pull_policy)
      ? ''
      : 'application.componentDetail.validation.pullPolicy',
    restartPolicy: componentRestartPolicyValues.includes(form.restart_policy)
      ? ''
      : 'application.componentDetail.validation.restartPolicy',
  };
}

export function componentFormErrorMessage(
  t: (key: string, params?: Record<string, unknown>) => string,
  error: ComponentFormError
): string {
  switch (error) {
    case 'user':
    case 'groupAdd':
    case 'nameImage':
    case 'componentName':
    case 'pullPolicy':
    case 'restartPolicy':
      return t(`application.componentDetail.validation.${error}`);
    case 'ports':
      return t('application.componentDetail.validation.invalidPort');
    case 'tmpfs':
      return t('application.componentDetail.validation.invalidTmpfs');
    case 'ulimits':
      return t('application.componentDetail.validation.invalidUlimit');
    case 'devices':
      return t('application.componentDetail.validation.invalidDevice');
    case 'healthcheck':
      return t('application.componentDetail.validation.healthcheckTest');
    case 'dependencies':
      return t('application.componentDetail.validation.rowIncomplete', {
        section: t('application.componentDetail.fields.dependency'),
      });
    default: {
      const section = t(`application.componentDetail.sections.${error}`);
      return t('application.componentDetail.validation.rowIncomplete', { section });
    }
  }
}

export function componentBasicRequestFromForm(
  form: Pick<
    ComponentForm,
    | 'name'
    | 'image'
    | 'artifact_registry_id'
    | 'artifact_id'
    | 'entrypoint'
    | 'command'
    | 'pull_policy'
    | 'restart_policy'
  >
): ComponentFormValidation<VersionComponentBasicUpdateReq> {
  const name = form.name.trim();
  const image = form.image.trim();
  if (name === '' || image === '') {
    return { valid: false, error: 'nameImage' };
  }
  if (!componentNamePattern.test(name)) {
    return { valid: false, error: 'componentName' };
  }
  if (!componentPullPolicyValues.includes(form.pull_policy)) {
    return { valid: false, error: 'pullPolicy' };
  }
  if (!componentRestartPolicyValues.includes(form.restart_policy)) {
    return { valid: false, error: 'restartPolicy' };
  }
  return {
    valid: true,
    value: {
      name,
      image,
      entrypoint: form.entrypoint,
      command: form.command,
      pull_policy: form.pull_policy,
      restart_policy: form.restart_policy,
      artifact_registry_id: form.artifact_registry_id.trim(),
      artifact_id: form.artifact_id.trim(),
    },
  };
}

export function componentIdentityRequestFromForm(
  form: Pick<ComponentForm, 'user' | 'group_add'>
): ComponentFormValidation<VersionComponentIdentityUpdateReq> {
  if (!validComponentUser(form.user)) {
    return { valid: false, error: 'user' };
  }
  const groupAdd = parseGroupAdd(form.group_add);
  if (groupAdd === null) {
    return { valid: false, error: 'groupAdd' };
  }
  return { valid: true, value: { user: optionalText(form.user), group_add: groupAdd } };
}

export function componentCreateRequestFromForm(
  form: Pick<
    ComponentForm,
    | 'name'
    | 'image'
    | 'artifact_registry_id'
    | 'artifact_id'
    | 'entrypoint'
    | 'command'
    | 'pull_policy'
    | 'restart_policy'
    | 'user'
    | 'group_add'
  >
): ComponentFormValidation<VersionComponentCreateReq> {
  const basic = componentBasicRequestFromForm(form);
  if (!basic.valid) {
    return basic;
  }
  const identity = componentIdentityRequestFromForm(form);
  if (!identity.valid) {
    return identity;
  }
  return {
    valid: true,
    value: {
      ...basic.value,
      ...identity.value,
      artifact_registry_id: basic.value.artifact_registry_id || undefined,
      artifact_id: basic.value.artifact_id || undefined,
    },
  };
}
