import { Boxes, Layers, LayoutGrid, MessageSquareText, Network, Play, Wrench } from '@lucide/vue';
import { PERMISSIONS } from '@/constants/permissions';
import type { NavigationBranch, NavigationScope } from './types';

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
export const secondaryNavigation: Record<NavigationScope, NavigationBranch[]> = {
  home: homeNavigation,
  settings: settingsNavigation,
  pipeline: pipelineNavigation,
  deployment: deploymentNavigation,
  assistant: assistantNavigation,
};
