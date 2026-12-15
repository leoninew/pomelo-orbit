import type {
  EnvironmentAccessCreateReq,
  EnvironmentAccessResp,
  EnvironmentAccessUpdateReq,
  EnvironmentLocalDisplayResp,
  EnvironmentResp,
  ProjectEnvironmentUpdateReq,
} from '@/gen/proto/orbit/v1/environment/environment';
import type { ProjectInitializationEnvironmentReq } from '@/gen/proto/orbit/v1/project_initialization/project_initialization';
import {
  defaultDeploymentWorkspaceRoot,
  isLocalWorkspaceRoot,
  isPlatformWorkspaceRoot,
} from '@/utils/deploymentEnvironment';

export type EnvironmentTargetType = 'local' | 'ssh';
export type EnvironmentPlatform = 'linux' | 'windows';
export type HostIdentityPolicy = 'negotiated' | 'stable';

export type AccessActivationDisabledReason = 'other_node' | 'platform_mismatch' | 'missing_node_id';

export type AccessProbeDisabledReason = 'needs_local_claim' | 'other_node' | 'missing_node_id';

export function findActiveEnvironmentAccess(
  environment: EnvironmentResp | undefined
): EnvironmentAccessResp | undefined {
  if (!environment?.accesses.length) {
    return undefined;
  }
  if (environment.active_access_id) {
    const matched = environment.accesses.find(
      (access) => access.id === environment.active_access_id
    );
    if (matched) {
      return matched;
    }
  }
  return environment.accesses.find((access) => access.is_active_on_node);
}

export function hasLocalEnvironmentAccess(environment: EnvironmentResp | undefined): boolean {
  return Boolean(environment?.accesses.some((access) => access.target_type === 'local'));
}

export function localPlatformMatchesEnvironment(
  environment: Pick<EnvironmentResp, 'platform' | 'local_display'> | undefined
): boolean {
  const localPlatform = environment?.local_display?.platform;
  if (!localPlatform || !environment?.platform) {
    return true;
  }
  return localPlatform === environment.platform;
}

export function canCreateLocalAccess(environment: EnvironmentResp | undefined): boolean {
  if (!environment || !environment.current_node_id || hasLocalEnvironmentAccess(environment)) {
    return false;
  }
  return localPlatformMatchesEnvironment(environment);
}

export function accessActivationDisabledReason(
  access: EnvironmentAccessResp,
  environment: Pick<EnvironmentResp, 'current_node_id' | 'platform' | 'local_display'>
): AccessActivationDisabledReason | null {
  if (access.can_activate_on_node) {
    return null;
  }
  if (!environment.current_node_id) {
    return 'missing_node_id';
  }
  if (
    access.target_type === 'local' &&
    access.local_node_id &&
    access.local_node_id !== environment.current_node_id
  ) {
    return 'other_node';
  }
  if (access.target_type === 'local' && !localPlatformMatchesEnvironment(environment)) {
    return 'platform_mismatch';
  }
  return 'other_node';
}

export function canProbeEnvironmentAccess(
  access: EnvironmentAccessResp,
  currentNodeId: string
): boolean {
  if (access.target_type === 'ssh') {
    return true;
  }
  return Boolean(currentNodeId && access.local_node_id && access.local_node_id === currentNodeId);
}

export function accessProbeDisabledReason(
  access: EnvironmentAccessResp,
  currentNodeId: string
): AccessProbeDisabledReason | null {
  if (canProbeEnvironmentAccess(access, currentNodeId)) {
    return null;
  }
  if (!currentNodeId) {
    return 'missing_node_id';
  }
  if (access.needs_local_claim || !access.local_node_id) {
    return 'needs_local_claim';
  }
  return 'other_node';
}

export type EnvironmentBaseForm = {
  platform: EnvironmentPlatform;
  workspaceRoot: string;
};

export type EnvironmentBaseFormErrors = {
  workspaceRoot: string;
};

export function emptyEnvironmentBaseForm(): EnvironmentBaseForm {
  return {
    platform: 'linux',
    workspaceRoot: '',
  };
}

export function emptyEnvironmentBaseFormErrors(): EnvironmentBaseFormErrors {
  return { workspaceRoot: '' };
}

export function hydrateEnvironmentBaseForm(environment: EnvironmentResp): EnvironmentBaseForm {
  return {
    platform: environment.platform === 'windows' ? 'windows' : 'linux',
    workspaceRoot: environment.workspace_root || '',
  };
}

export function validateEnvironmentBaseForm(
  form: EnvironmentBaseForm,
  messages: { workspaceRoot: string }
): EnvironmentBaseFormErrors {
  return {
    workspaceRoot: isPlatformWorkspaceRoot(form.platform, form.workspaceRoot)
      ? ''
      : messages.workspaceRoot,
  };
}

export function environmentUpdateRequestFromBaseForm(
  form: EnvironmentBaseForm
): ProjectEnvironmentUpdateReq {
  return {
    platform: form.platform,
    workspace_root: form.workspaceRoot.trim(),
  };
}

export type EnvironmentAccessForm = {
  name: string;
  targetType: EnvironmentTargetType;
  host: string;
  port: number;
  username: string;
  hostIdentityPolicy: HostIdentityPolicy;
  activate: boolean;
  bindToNode: boolean;
};

export type EnvironmentAccessFormErrors = {
  name: string;
  host: string;
  port: string;
  username: string;
};

export type EnvironmentAccessFormMessages = {
  name: string;
  nameDuplicate: string;
  host: string;
  port: string;
  username: string;
};

export function emptyEnvironmentAccessForm(
  defaultTargetType: EnvironmentTargetType = 'ssh',
  localDisplay?: EnvironmentLocalDisplayResp,
  environmentPlatform?: string
): EnvironmentAccessForm {
  const prefillLocalSSH =
    defaultTargetType === 'ssh' &&
    Boolean(localDisplay) &&
    (!environmentPlatform || localDisplay?.platform === environmentPlatform);
  return {
    name: '',
    targetType: defaultTargetType,
    host: prefillLocalSSH ? localDisplay?.host || '' : '',
    port: 22,
    username: prefillLocalSSH ? localDisplay?.username || '' : '',
    hostIdentityPolicy: 'negotiated',
    activate: true,
    bindToNode: false,
  };
}

export function emptyEnvironmentAccessFormErrors(): EnvironmentAccessFormErrors {
  return { name: '', host: '', port: '', username: '' };
}

export function hydrateEnvironmentAccessForm(access: EnvironmentAccessResp): EnvironmentAccessForm {
  if (access.target_type === 'ssh' && access.ssh) {
    return {
      name: access.name,
      targetType: 'ssh',
      host: access.ssh.host || '',
      port: access.ssh.port || 22,
      username: access.ssh.username || '',
      hostIdentityPolicy: access.ssh.host_identity_policy as HostIdentityPolicy,
      activate: access.is_active_on_node,
      bindToNode: false,
    };
  }
  return {
    name: access.name,
    targetType: 'local',
    host: '',
    port: 22,
    username: '',
    hostIdentityPolicy: 'negotiated',
    activate: access.is_active_on_node,
    bindToNode: false,
  };
}

export function applyAccessTargetType(
  form: EnvironmentAccessForm,
  targetType: EnvironmentTargetType,
  localDisplay?: EnvironmentLocalDisplayResp,
  environmentPlatform?: string
): EnvironmentAccessForm {
  const next: EnvironmentAccessForm = { ...form, targetType };
  if (
    targetType === 'ssh' &&
    localDisplay &&
    (!environmentPlatform || localDisplay.platform === environmentPlatform)
  ) {
    next.host = next.host || localDisplay.host || '';
    next.username = next.username || localDisplay.username || '';
  }
  return next;
}

export function validateEnvironmentAccessForm(
  form: EnvironmentAccessForm,
  messages: EnvironmentAccessFormMessages,
  options?: { existingNames?: string[] }
): EnvironmentAccessFormErrors {
  const errors = emptyEnvironmentAccessFormErrors();
  const trimmedName = form.name.trim();
  const nameLength = Array.from(trimmedName).length;
  if (!trimmedName || nameLength > 100 || /[\r\n]/.test(trimmedName)) {
    errors.name = messages.name;
  } else if (options?.existingNames?.includes(trimmedName)) {
    errors.name = messages.nameDuplicate;
  }
  if (form.targetType === 'local') {
    return errors;
  }
  errors.host = form.host.trim() && !/\s/.test(form.host) ? '' : messages.host;
  errors.port =
    Number.isInteger(form.port) && form.port >= 1 && form.port <= 65535 ? '' : messages.port;
  errors.username = form.username.trim() && !/[\r\n]/.test(form.username) ? '' : messages.username;
  return errors;
}

export function environmentAccessFormHasErrors(errors: EnvironmentAccessFormErrors): boolean {
  return Object.values(errors).some(Boolean);
}

export function assignEnvironmentAccessFormErrors(
  target: EnvironmentAccessFormErrors,
  next: EnvironmentAccessFormErrors
): void {
  target.name = next.name;
  target.host = next.host;
  target.port = next.port;
  target.username = next.username;
}

export function accessCreateRequestFromForm(
  form: EnvironmentAccessForm
): EnvironmentAccessCreateReq {
  if (form.targetType === 'local') {
    return {
      name: form.name.trim(),
      target_type: 'local',
      activate: form.activate,
    };
  }
  return {
    name: form.name.trim(),
    target_type: 'ssh',
    activate: form.activate,
    ssh: {
      host: form.host.trim(),
      port: form.port,
      username: form.username.trim(),
      host_identity_policy: form.hostIdentityPolicy,
    },
  };
}

export function accessUpdateRequestFromForm(
  form: EnvironmentAccessForm
): EnvironmentAccessUpdateReq {
  if (form.targetType === 'local') {
    return {
      name: form.name.trim(),
      bind_to_node: form.bindToNode,
    };
  }
  return {
    name: form.name.trim(),
    bind_to_node: false,
    ssh: {
      host: form.host.trim(),
      port: form.port,
      username: form.username.trim(),
      host_identity_policy: form.hostIdentityPolicy,
    },
  };
}

export type EnvironmentForm = {
  targetType: EnvironmentTargetType;
  platform: EnvironmentPlatform;
  accessName: string;
  host: string;
  port: number;
  username: string;
  workspaceRoot: string;
  hostIdentityPolicy: HostIdentityPolicy;
};

export type EnvironmentFormErrors = {
  host: string;
  port: string;
  username: string;
  workspaceRoot: string;
};

export type EnvironmentFormMessages = Pick<
  EnvironmentFormErrors,
  'host' | 'port' | 'username' | 'workspaceRoot'
>;

export function emptyEnvironmentForm(): EnvironmentForm {
  return {
    targetType: 'local',
    platform: 'linux',
    accessName: '',
    host: '',
    port: 22,
    username: '',
    workspaceRoot: '',
    hostIdentityPolicy: 'negotiated',
  };
}

export function emptyEnvironmentFormErrors(): EnvironmentFormErrors {
  return { host: '', port: '', username: '', workspaceRoot: '' };
}

function primaryAccess(
  environment: EnvironmentResp | undefined
): EnvironmentAccessResp | undefined {
  return findActiveEnvironmentAccess(environment) ?? environment?.accesses[0];
}

export function hydrateEnvironmentForm(
  environment: EnvironmentResp | undefined,
  localWorkspaceRoot = '',
  localDisplay?: EnvironmentLocalDisplayResp
): EnvironmentForm {
  const form = emptyEnvironmentForm();
  const display = localDisplay ?? environment?.local_display;
  if (!environment) {
    form.platform = display?.platform === 'windows' ? 'windows' : 'linux';
    form.workspaceRoot = localWorkspaceRoot;
    return form;
  }
  const access = primaryAccess(environment);
  form.platform = (environment.platform || display?.platform) === 'windows' ? 'windows' : 'linux';
  if (access?.target_type === 'ssh' && access.ssh) {
    form.targetType = 'ssh';
    form.accessName = access.name;
    form.host = access.ssh.host || '';
    form.port = access.ssh.port || 22;
    form.username = access.ssh.username || '';
    form.workspaceRoot = environment.workspace_root || defaultDeploymentWorkspaceRoot();
    form.hostIdentityPolicy = access.ssh.host_identity_policy as HostIdentityPolicy;
    return form;
  }
  form.targetType = 'local';
  form.accessName = access?.name || '';
  form.workspaceRoot = environment.workspace_root || localWorkspaceRoot;
  return form;
}

export function environmentWorkspacePlaceholder(
  form: EnvironmentForm,
  localWorkspaceRoot: string
): string {
  return form.targetType === 'local' ? localWorkspaceRoot : defaultDeploymentWorkspaceRoot();
}

export function applyEnvironmentTargetType(
  form: EnvironmentForm,
  targetType: EnvironmentTargetType,
  localDisplay: EnvironmentLocalDisplayResp | undefined,
  localWorkspaceRoot: string
): EnvironmentForm {
  const next = { ...form, targetType };
  if (targetType === 'ssh') {
    if (
      form.targetType !== 'ssh' &&
      (localDisplay?.platform === 'linux' || localDisplay?.platform === 'windows')
    ) {
      next.platform = localDisplay.platform;
    }
    if (!isPlatformWorkspaceRoot(next.platform, next.workspaceRoot)) {
      next.workspaceRoot = defaultDeploymentWorkspaceRoot();
    }
    if (localDisplay && next.platform === localDisplay.platform) {
      next.host = next.host || localDisplay.host || '';
      next.username = next.username || localDisplay.username || '';
    }
    return next;
  }
  if (localDisplay?.platform === 'linux' || localDisplay?.platform === 'windows') {
    next.platform = localDisplay.platform;
  }
  if (!isLocalWorkspaceRoot(next.workspaceRoot)) {
    next.workspaceRoot = localWorkspaceRoot;
  }
  return next;
}

export function applyEnvironmentPlatform(
  form: EnvironmentForm,
  platform: EnvironmentPlatform,
  localDisplay: EnvironmentLocalDisplayResp | undefined
): EnvironmentForm {
  const next = { ...form, platform };
  if (!isPlatformWorkspaceRoot(platform, next.workspaceRoot)) {
    next.workspaceRoot = defaultDeploymentWorkspaceRoot();
  }
  if (form.targetType === 'ssh' && localDisplay && platform === localDisplay.platform) {
    next.host = next.host || localDisplay.host || '';
    next.username = next.username || localDisplay.username || '';
  }
  return next;
}

export function validateEnvironmentForm(
  form: EnvironmentForm,
  messages: EnvironmentFormMessages
): EnvironmentFormErrors {
  const errors = emptyEnvironmentFormErrors();
  if (form.targetType === 'local') {
    errors.workspaceRoot = isLocalWorkspaceRoot(form.workspaceRoot) ? '' : messages.workspaceRoot;
    return errors;
  }
  errors.host = form.host.trim() && !/\s/.test(form.host) ? '' : messages.host;
  errors.port =
    Number.isInteger(form.port) && form.port >= 1 && form.port <= 65535 ? '' : messages.port;
  errors.username = form.username.trim() && !/[\r\n]/.test(form.username) ? '' : messages.username;
  errors.workspaceRoot = isPlatformWorkspaceRoot(form.platform, form.workspaceRoot)
    ? ''
    : messages.workspaceRoot;
  return errors;
}

export function environmentFormHasErrors(errors: EnvironmentFormErrors): boolean {
  return Object.values(errors).some(Boolean);
}

export function assignEnvironmentFormErrors(
  target: EnvironmentFormErrors,
  next: EnvironmentFormErrors
): void {
  target.host = next.host;
  target.port = next.port;
  target.username = next.username;
  target.workspaceRoot = next.workspaceRoot;
}

export function initializationEnvironmentRequestFromForm(
  form: EnvironmentForm
): ProjectInitializationEnvironmentReq {
  if (form.targetType === 'local') {
    return {
      target_type: 'local',
      platform: form.platform,
      workspace_root: form.workspaceRoot.trim(),
      access_name: form.accessName.trim(),
    };
  }
  return {
    target_type: 'ssh',
    platform: form.platform,
    workspace_root: form.workspaceRoot.trim(),
    access_name: form.accessName.trim(),
    ssh: {
      host: form.host.trim(),
      port: form.port,
      username: form.username.trim(),
      host_identity_policy: form.hostIdentityPolicy,
    },
  };
}

export function environmentFormDirty(
  form: EnvironmentForm,
  environment: EnvironmentResp | undefined
): boolean {
  if (!environment) {
    return true;
  }
  const access = primaryAccess(environment);
  if (!access || form.targetType !== access.target_type) {
    return true;
  }
  if (form.workspaceRoot.trim() !== environment.workspace_root) {
    return true;
  }
  if (form.targetType === 'local') {
    return false;
  }
  const ssh = access.ssh;
  return (
    !ssh ||
    form.platform !== environment.platform ||
    form.host.trim() !== ssh.host ||
    form.port !== ssh.port ||
    form.username.trim() !== ssh.username ||
    form.hostIdentityPolicy !== ssh.host_identity_policy
  );
}
