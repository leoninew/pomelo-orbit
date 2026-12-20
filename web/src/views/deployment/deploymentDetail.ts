import type { DeploymentResp } from '@/gen/proto/orbit/v1/deployment/deployment';
import { ApiError } from '@/utils/api-error';

export function parseDeploymentPullPolicy(optionsJson?: string): string | undefined {
  if (!optionsJson) {
    return undefined;
  }
  try {
    const options = JSON.parse(optionsJson) as { pull_policy?: unknown } | null;
    if (typeof options?.pull_policy === 'string' && options.pull_policy.trim()) {
      return options.pull_policy;
    }
    return undefined;
  } catch {
    return undefined;
  }
}

export function deploymentServiceLabel(
  deployment?: Pick<DeploymentResp, 'application_name' | 'application_id' | 'service_id'>
): string {
  return deployment?.application_name || deployment?.application_id || deployment?.service_id || '';
}

export function isTerminalDeploymentRefreshError(error: unknown): boolean {
  if (error instanceof ApiError) {
    return error.status === 401 || error.status === 403 || error.status === 404;
  }
  if (typeof error === 'object' && error !== null && 'status' in error) {
    const status = (error as { status?: unknown }).status;
    return status === 401 || status === 403 || status === 404;
  }
  return false;
}
