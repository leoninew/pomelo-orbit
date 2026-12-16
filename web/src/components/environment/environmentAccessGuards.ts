import type {
  EnvironmentAccessResp,
  EnvironmentResp,
} from '@/gen/proto/orbit/v1/environment/environment';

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
