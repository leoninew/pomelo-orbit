import { Boxes, Layers, LayoutGrid, MessageSquareText, Network, Play, Wrench } from '@lucide/vue';
import type { Component } from 'vue';
import type { RouteLocationNormalizedLoaded } from 'vue-router';
import { PERMISSIONS } from '@/constants/permissions';

export type PrimaryNavigationKey = 'pipeline' | 'deployment' | 'assistant' | 'settings';
export type NavigationScope = 'home' | PrimaryNavigationKey;

/** Level-2 leaf (navigable route). */
export interface NavigationLeaf {
  key: string;
  labelKey: string;
  path: string;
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
};

const homeNavigation: NavigationBranch[] = [
  {
    key: 'workspace',
    labelKey: 'nav.groups.workspace',
    icon: LayoutGrid,
    children: [{ key: 'home', labelKey: 'nav.home', path: '/' }],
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
      },
      {
        key: 'services',
        labelKey: 'nav.services',
        path: '/services',
      },
      {
        key: 'deployments',
        labelKey: 'nav.deployments',
        path: '/deployments',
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
      },
      {
        key: 'dns',
        labelKey: 'nav.dns',
        path: '/dns',
      },
      {
        key: 'route',
        labelKey: 'nav.routes',
        path: '/routes',
      },
      {
        key: 'traefikroutes',
        labelKey: 'nav.traefikRoutes',
        path: '/route/traefik',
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
      },
      {
        key: 'artifact-registries',
        labelKey: 'nav.artifactRegistries',
        path: '/artifact-registry',
      },
      {
        key: 'artifacts',
        labelKey: 'nav.artifacts',
        path: '/artifact',
      },
      {
        key: 'credentials',
        labelKey: 'nav.credentials',
        path: '/repository-credential',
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
      },
      {
        key: 'pipelinestages',
        labelKey: 'nav.pipelineStages',
        path: '/pipeline-stage',
      },
      {
        key: 'pipelineruns',
        labelKey: 'nav.pipelineRuns',
        path: '/pipeline-run',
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
        permission: PERMISSIONS.DIALOGUE_READ,
      },
    ],
  },
];

/** Two-level secondary navigation keyed by scope. */
export const secondaryNavigation: Record<NavigationScope, NavigationBranch[]> = {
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
          path: item.path,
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

export const primaryNavigation = [
  {
    key: 'assistant',
    labelKey: 'nav.assistant',
    path: '/assistant',
    permission: PERMISSIONS.DIALOGUE_READ,
  },
  {
    key: 'pipeline',
    labelKey: 'nav.continuousIntegration',
    path: firstNavigationPath(secondaryNavigation.pipeline),
  },
  {
    key: 'deployment',
    labelKey: 'nav.continuousDeployment',
    path: firstNavigationPath(secondaryNavigation.deployment),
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
    .map(({ key, labelKey, path }) => ({
      key,
      label: options.t(labelKey),
      labelKey,
      path,
    }));
}

export function getNavigationScope(path: string): NavigationScope | null {
  if (path === '/assistant') {
    return 'assistant';
  }
  if (
    path === '/' ||
    path === '/home' ||
    path === '/projects' ||
    path.startsWith('/project/') ||
    path === '/users' ||
    path.startsWith('/user/') ||
    path === '/roles' ||
    path.startsWith('/role/') ||
    path === '/login-history' ||
    path === '/mcp-access-token' ||
    path === '/environment' ||
    path === '/settings'
  ) {
    return path === '/' || path === '/home' ? 'home' : 'settings';
  }
  if (
    path === '/pipeline' ||
    path.startsWith('/pipeline/') ||
    path === '/pipeline-stage' ||
    path.startsWith('/pipeline-stage/') ||
    path === '/pipeline-run' ||
    path.startsWith('/pipeline-run/') ||
    path === '/repository' ||
    path.startsWith('/repository/') ||
    path === '/artifact-registry' ||
    path.startsWith('/artifact-registry/') ||
    path === '/artifact' ||
    path.startsWith('/artifact/') ||
    path === '/repository-credential' ||
    path.startsWith('/repository-credential/')
  ) {
    return 'pipeline';
  }
  if (
    path === '/application' ||
    path.startsWith('/application/') ||
    path === '/applications' ||
    path === '/version' ||
    path.startsWith('/version/') ||
    path === '/versions' ||
    path === '/service' ||
    path.startsWith('/service/') ||
    path === '/services' ||
    path === '/deployment' ||
    path.startsWith('/deployment/') ||
    path === '/deployments' ||
    path === '/gateway' ||
    path === '/dns' ||
    path === '/route' ||
    path.startsWith('/route/') ||
    path === '/routes'
  ) {
    return 'deployment';
  }
  return null;
}

export function getPrimaryNavigationKey(path: string): PrimaryNavigationKey | null {
  const scope = getNavigationScope(path);
  return scope === 'home' ? null : scope;
}

export function getProjectSwitchListPath(route: RouteLocationNormalizedLoaded): string | null {
  if (Object.keys(route.params).length === 0) {
    return null;
  }
  const scope = getNavigationScope(route.path);
  if (!scope) {
    return null;
  }
  return (
    secondaryNavigation[scope]
      .flatMap((branch) => branch.children)
      .find((item) => item.key === route.meta.menuKey)?.path ?? null
  );
}
