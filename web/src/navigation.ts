import { Boxes, Layers, LayoutGrid, MessageSquareText, Network, Play, Wrench } from '@lucide/vue';
import type { Component } from 'vue';
import type { RouteLocationNormalizedLoaded, RouteLocationRaw } from 'vue-router';
import { PERMISSIONS } from '@/constants/permissions';
import {
  isProjectInitializationPath,
  projectPath,
  stripProjectPrefix,
} from '@/router/projectScope';

export type PrimaryNavigationKey = 'pipeline' | 'deployment' | 'assistant' | 'settings';
export type NavigationScope = 'home' | PrimaryNavigationKey;

/** Level-2 leaf (navigable route). */
export interface NavigationLeaf {
  key: string;
  labelKey: string;
  path: string;
  projectScoped?: boolean;
  permission?: string;
}

/** Level-1 parent (expandable; not a route by itself). */
export interface NavigationBranch {
  key: string;
  labelKey: string;
  icon: Component;
  children: NavigationLeaf[];
}

export interface PrimaryNavigationEntry {
  key: PrimaryNavigationKey;
  labelKey: string;
  path: string;
  projectScoped?: boolean;
  permission?: string;
}

export interface ResolvedPrimaryNavigationEntry {
  key: PrimaryNavigationKey;
  label: string;
  labelKey: string;
  path: string;
}

export interface ResolvedNavigationLeaf {
  key: string;
  label: string;
  path: string;
}

export interface ResolvedNavigationBranch {
  key: string;
  label: string;
  icon: Component;
  /** First child path; used when the sidebar is collapsed. */
  path: string;
  children: ResolvedNavigationLeaf[];
}

export type ResolveNavigationOptions = {
  hasPermission: (permission: string) => boolean;
  t: (key: string) => string;
  projectId: string | null;
};

function resolveEntryPath(
  entry: { path: string; projectScoped?: boolean },
  projectId: string | null
): string {
  if (!entry.projectScoped) {
    return entry.path;
  }
  return projectId ? projectPath(projectId, entry.path) : '/projects';
}

const homeNavigation: NavigationBranch[] = [
  {
    key: 'workspace',
    labelKey: 'nav.groups.workspace',
    icon: LayoutGrid,
    children: [{ key: 'home', labelKey: 'nav.home', path: '/', projectScoped: true }],
  },
];

const settingsNavigation: NavigationBranch[] = [
  {
    key: 'project',
    labelKey: 'nav.groups.project',
    icon: LayoutGrid,
    children: [
      {
        key: 'projects',
        labelKey: 'nav.projects',
        path: '/projects',
      },
      {
        key: 'environment',
        labelKey: 'nav.environment',
        path: '/environment',
        projectScoped: true,
      },
    ],
  },
  {
    key: 'admin',
    labelKey: 'nav.groups.admin',
    icon: Wrench,
    children: [
      {
        key: 'users',
        labelKey: 'nav.users',
        path: '/users',
        permission: PERMISSIONS.USER_READ,
      },
      {
        key: 'roles',
        labelKey: 'nav.roles',
        path: '/roles',
        permission: PERMISSIONS.ROLE_READ,
      },
      {
        key: 'loginhistory',
        labelKey: 'nav.loginHistory',
        path: '/login-history',
        permission: PERMISSIONS.LOGIN_READ,
      },
      {
        key: 'mcpAccessTokens',
        labelKey: 'nav.mcpAccessTokens',
        path: '/mcp-access-token',
      },
      {
        key: 'settings',
        labelKey: 'nav.settings',
        path: '/settings',
        permission: PERMISSIONS.SETTING_READ,
      },
    ],
  },
];

const deploymentNavigation: NavigationBranch[] = [
  {
    key: 'delivery',
    labelKey: 'nav.groups.delivery',
    icon: Layers,
    children: [
      {
        key: 'applications',
        labelKey: 'nav.applications',
        path: '/applications',
        projectScoped: true,
      },
      {
        key: 'services',
        labelKey: 'nav.services',
        path: '/services',
        projectScoped: true,
      },
      {
        key: 'deployments',
        labelKey: 'nav.deployments',
        path: '/deployments',
        projectScoped: true,
      },
    ],
  },
  {
    key: 'ingress',
    labelKey: 'nav.groups.ingress',
    icon: Network,
    children: [
      {
        key: 'gateway',
        labelKey: 'nav.gateway',
        path: '/gateway',
        projectScoped: true,
      },
      {
        key: 'dns',
        labelKey: 'nav.dns',
        path: '/dns',
        projectScoped: true,
      },
      {
        key: 'route',
        labelKey: 'nav.routes',
        path: '/routes',
        projectScoped: true,
      },
      {
        key: 'traefikroutes',
        labelKey: 'nav.traefikRoutes',
        path: '/route/traefik',
        projectScoped: true,
      },
    ],
  },
];

const pipelineNavigation: NavigationBranch[] = [
  {
    key: 'code',
    labelKey: 'nav.groups.code',
    icon: Boxes,
    children: [
      {
        key: 'repository',
        labelKey: 'nav.repositories',
        path: '/repository',
        projectScoped: true,
      },
      {
        key: 'artifact-registries',
        labelKey: 'nav.artifactRegistries',
        path: '/artifact-registry',
        projectScoped: true,
      },
      {
        key: 'artifacts',
        labelKey: 'nav.artifacts',
        path: '/artifact',
        projectScoped: true,
      },
      {
        key: 'credentials',
        labelKey: 'nav.credentials',
        path: '/repository-credential',
        projectScoped: true,
      },
    ],
  },
  {
    key: 'pipeline',
    labelKey: 'nav.groups.pipeline',
    icon: Play,
    children: [
      {
        key: 'pipelines',
        labelKey: 'nav.pipelines',
        path: '/pipeline',
        projectScoped: true,
      },
      {
        key: 'pipelinestages',
        labelKey: 'nav.pipelineStages',
        path: '/pipeline-stage',
        projectScoped: true,
      },
      {
        key: 'pipelineruns',
        labelKey: 'nav.pipelineRuns',
        path: '/pipeline-run',
        projectScoped: true,
      },
    ],
  },
];

const assistantNavigation: NavigationBranch[] = [
  {
    key: 'assistant',
    labelKey: 'nav.assistant',
    icon: MessageSquareText,
    children: [
      {
        key: 'assistant',
        labelKey: 'nav.assistant',
        path: '/assistant',
        projectScoped: true,
        permission: PERMISSIONS.DIALOGUE_READ,
      },
    ],
  },
];

/** Two-level secondary navigation keyed by scope. */
const secondaryNavigation: Record<NavigationScope, NavigationBranch[]> = {
  home: homeNavigation,
  settings: settingsNavigation,
  pipeline: pipelineNavigation,
  deployment: deploymentNavigation,
  assistant: assistantNavigation,
};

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
