import type { Router } from 'vue-router';
import { projectInitializationApi } from '@/api/project/initialization';
import type { ProjectInitializationStatusResp } from '@/gen/proto/orbit/v1/project_initialization/project_initialization';
import { isProjectInitializationPath, projectPath } from '@/router/projectScope';

export function defaultReadyRedirect(projectId: string): string {
  return projectPath(projectId, '/gateway');
}

/**
 * Resolve the destination after project initialization has completed.
 *
 * On normal setup, open the managed Gateway for the project. A CI or CD action
 * may return to its originating page after initialization; external and wizard
 * URLs are ignored.
 */
export function resolveInitializationCompletionRedirect(
  projectId: string,
  returnTo?: unknown
): string {
  if (
    typeof returnTo === 'string' &&
    returnTo.startsWith('/') &&
    !returnTo.startsWith('//') &&
    !isProjectInitializationPath(returnTo.split('?')[0])
  ) {
    return returnTo;
  }
  return defaultReadyRedirect(projectId);
}

export type ExecutionPurpose = 'ci' | 'cd';

export function isExecutionEnvironmentReady(
  status: ProjectInitializationStatusResp,
  purpose: ExecutionPurpose
): boolean {
  return status.status === 'ready' || (purpose === 'ci' && status.status === 'needs_gateway');
}

export async function ensureProjectExecutionReady(
  projectId: string,
  router: Router,
  purpose: ExecutionPurpose
): Promise<boolean> {
  const status = await projectInitializationApi.getStatus(projectId);
  if (isExecutionEnvironmentReady(status, purpose)) {
    return true;
  }
  await router.push({
    name: 'ProjectInitialization',
    params: { id: projectId },
    query: { purpose, returnTo: router.currentRoute.value.fullPath },
  });
  return false;
}
