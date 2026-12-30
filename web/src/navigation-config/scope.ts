import type { RouteLocationNormalizedLoaded, RouteLocationRaw } from 'vue-router';
import {
  isProjectInitializationPath,
  projectPath,
  stripProjectPrefix,
} from '@/router/projectScope';
import { secondaryNavigation } from './secondary';
import type { NavigationScope, PrimaryNavigationKey } from './types';

export function getNavigationScope(path: string): NavigationScope | null {
  const stripped = stripProjectPrefix(path);
  if (stripped) {
    const subPath = stripped.subPath;
    if (subPath === '/') {
      return 'home';
    }
    if (subPath === '/assistant') {
      return 'assistant';
    }
    if (subPath === '/environment') {
      return 'settings';
    }
    if (
      subPath === '/pipeline' ||
      subPath.startsWith('/pipeline/') ||
      subPath === '/pipeline-stage' ||
      subPath.startsWith('/pipeline-stage/') ||
      subPath === '/pipeline-run' ||
      subPath.startsWith('/pipeline-run/') ||
      subPath === '/repository' ||
      subPath.startsWith('/repository/') ||
      subPath === '/artifact-registry' ||
      subPath.startsWith('/artifact-registry/') ||
      subPath === '/artifact' ||
      subPath.startsWith('/artifact/') ||
      subPath === '/repository-credential' ||
      subPath.startsWith('/repository-credential/')
    ) {
      return 'pipeline';
    }
    if (
      subPath === '/application' ||
      subPath.startsWith('/application/') ||
      subPath === '/applications' ||
      subPath === '/version' ||
      subPath.startsWith('/version/') ||
      subPath === '/versions' ||
      subPath === '/service' ||
      subPath.startsWith('/service/') ||
      subPath === '/services' ||
      subPath === '/deployment' ||
      subPath.startsWith('/deployment/') ||
      subPath === '/deployments' ||
      subPath === '/gateway' ||
      subPath === '/dns' ||
      subPath.startsWith('/dns/') ||
      subPath === '/route' ||
      subPath.startsWith('/route/') ||
      subPath === '/routes'
    ) {
      return 'deployment';
    }
    return null;
  }

  if (path === '/' || path === '/home') {
    return 'home';
  }
  if (
    path === '/projects' ||
    path.startsWith('/project/') ||
    path === '/users' ||
    path.startsWith('/user/') ||
    path === '/roles' ||
    path.startsWith('/role/') ||
    path === '/login-history' ||
    path === '/mcp-access-token' ||
    path === '/settings'
  ) {
    return 'settings';
  }
  return null;
}

export function getPrimaryNavigationKey(path: string): PrimaryNavigationKey | null {
  const scope = getNavigationScope(path);
  return scope === 'home' ? null : scope;
}

/**
 * Resolve the target route when switching projects from the current route.
 * Returns `null` on global pages (caller updates activeProjectId without navigating).
 */
export function resolveProjectSwitchTarget(
  route: Pick<RouteLocationNormalizedLoaded, 'path' | 'params' | 'meta'>,
  targetProjectId: string
): string | RouteLocationRaw | null {
  if (isProjectInitializationPath(route.path)) {
    return { name: 'ProjectInitialization', params: { id: targetProjectId } };
  }
  const stripped = stripProjectPrefix(route.path);
  if (!stripped) {
    return null;
  }
  const hasEntityParams = Object.keys(route.params).some((key) => key !== 'projectId');
  if (hasEntityParams) {
    const scope = getNavigationScope(route.path);
    const listPath = scope
      ? (secondaryNavigation[scope]
          .flatMap((branch) => branch.children)
          .find((item) => item.key === route.meta.menuKey)?.path ?? null)
      : null;
    return projectPath(targetProjectId, listPath ?? '');
  }
  return projectPath(targetProjectId, stripped.subPath);
}
