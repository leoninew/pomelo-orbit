import { PERMISSIONS } from '@/constants/permissions';
import { projectPath } from '@/router/projectScope';
import { secondaryNavigation } from './secondary';
import type {
  NavigationBranch,
  NavigationScope,
  PrimaryNavigationEntry,
  ResolvedNavigationBranch,
  ResolvedPrimaryNavigationEntry,
  ResolveNavigationOptions,
} from './types';

function resolveEntryPath(
  entry: { path: string; projectScoped?: boolean },
  projectId: string | null
): string {
  if (!entry.projectScoped) {
    return entry.path;
  }
  return projectId ? projectPath(projectId, entry.path) : '/projects';
}

export function firstNavigationPath(branches: NavigationBranch[]): string {
  for (const branch of branches) {
    const leaf = branch.children.find((entry) => entry.path);
    if (leaf) {
      return leaf.path;
    }
  }
  return '/';
}

export function resolveSecondaryNavigation(
  scope: NavigationScope,
  options: ResolveNavigationOptions
): ResolvedNavigationBranch[] {
  return secondaryNavigation[scope]
    .map((branch) => {
      const children = branch.children
        .filter((item) => !item.permission || options.hasPermission(item.permission))
        .map((item) => ({
          key: item.key,
          label: options.t(item.labelKey),
          path: resolveEntryPath(item, options.projectId),
        }))
        .filter((item) => item.path);

      return {
        key: branch.key,
        label: options.t(branch.labelKey),
        icon: branch.icon,
        path: children[0]?.path ?? '',
        children,
      };
    })
    .filter((branch) => branch.children.length > 0);
}

export function getSecondaryNavigationTitle(
  scope: NavigationScope,
  menuKey: string,
  t: (key: string) => string
): string | null {
  const branch = secondaryNavigation[scope].find((item) =>
    item.children.some((child) => child.key === menuKey)
  );
  const leaf = branch?.children.find((item) => item.key === menuKey);
  if (!branch || !leaf) {
    return null;
  }
  return branch.labelKey === leaf.labelKey
    ? t(leaf.labelKey)
    : `${t(branch.labelKey)} ${t(leaf.labelKey)}`;
}

const primaryNavigation = [
  {
    key: 'assistant',
    labelKey: 'nav.assistant',
    path: '/assistant',
    projectScoped: true,
    permission: PERMISSIONS.DIALOGUE_READ,
  },
  {
    key: 'pipeline',
    labelKey: 'nav.continuousIntegration',
    path: firstNavigationPath(secondaryNavigation.pipeline),
    projectScoped: true,
  },
  {
    key: 'deployment',
    labelKey: 'nav.continuousDeployment',
    path: firstNavigationPath(secondaryNavigation.deployment),
    projectScoped: true,
  },
  {
    key: 'settings',
    labelKey: 'nav.systemManagement',
    path: firstNavigationPath(secondaryNavigation.settings),
  },
] satisfies PrimaryNavigationEntry[];

export function resolvePrimaryNavigation(
  options: ResolveNavigationOptions
): ResolvedPrimaryNavigationEntry[] {
  return primaryNavigation
    .filter((item) => !item.permission || options.hasPermission(item.permission))
    .map((item) => ({
      key: item.key,
      label: options.t(item.labelKey),
      labelKey: item.labelKey,
      path: resolveEntryPath(item, options.projectId),
    }));
}
