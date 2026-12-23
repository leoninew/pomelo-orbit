import { createRouter, createWebHistory } from 'vue-router';
import i18n, { onLocaleChange } from '@/i18n';
import {
  getNavigationScope,
  getSecondaryNavigationTitle,
  resolveProjectSwitchTarget,
} from '@/navigation';
import { projectPath } from '@/router/projectScope';
import { useAuthStore } from '@/stores/auth';
import { useProjectStore } from '@/stores/project';
import { PERMISSIONS } from '@/constants/permissions';
import { resolveLoginRedirect } from '@/utils/login-redirect';
import { useToast } from '@/composables/useToast';

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/login',
      name: 'Login',
      component: () => import('@/views/auth/Login.vue'),
      meta: { titleKey: 'login.pageTitle', public: true, standalone: true },
    },
    {
      path: '/google/callback',
      name: 'GoogleCallback',
      component: () => import('@/views/auth/GoogleCallback.vue'),
      meta: { titleKey: 'login.googlePageTitle', public: true, standalone: true },
    },
    {
      path: '/403',
      name: 'Forbidden',
      component: () => import('@/views/auth/ForbiddenPage.vue'),
      meta: { titleKey: 'forbidden.title' },
    },
    {
      path: '/',
      name: 'Root',
      component: { render: () => null },
      meta: { titleKey: 'home.pageTitle', menuKey: 'home' },
    },
    {
      path: '/home',
      redirect: '/',
    },
    {
      path: '/projects',
      name: 'Projects',
      component: () => import('@/views/project/ProjectPage.vue'),
      meta: { menuKey: 'projects' },
    },
    {
      path: '/project/:id/initialization',
      name: 'ProjectInitialization',
      component: () => import('@/views/project/ProjectInitializationPage.vue'),
      props: true,
      meta: { menuKey: 'projects' },
    },
    {
      path: '/project/:id',
      name: 'ProjectDetail',
      component: () => import('@/views/project/ProjectDetail.vue'),
      props: true,
      meta: { menuKey: 'projects' },
    },
    {
      path: '/users',
      name: 'Users',
      component: () => import('@/views/user/UserPage.vue'),
      meta: { menuKey: 'users', permission: PERMISSIONS.USER_READ },
    },
    {
      path: '/user/:id',
      name: 'UserDetail',
      component: () => import('@/views/user/UserDetail.vue'),
      props: true,
      meta: { menuKey: 'users', permission: PERMISSIONS.USER_READ },
    },
    {
      path: '/roles',
      name: 'Roles',
      component: () => import('@/views/role/RolePage.vue'),
      meta: { menuKey: 'roles', permission: PERMISSIONS.ROLE_READ },
    },
    {
      path: '/role/:id',
      name: 'RoleDetail',
      component: () => import('@/views/role/RoleDetail.vue'),
      props: true,
      meta: { menuKey: 'roles', permission: PERMISSIONS.ROLE_READ },
    },
    {
      path: '/login-history',
      name: 'LoginHistory',
      component: () => import('@/views/auth/LoginHistoryPage.vue'),
      meta: { menuKey: 'loginhistory', permission: PERMISSIONS.LOGIN_READ },
    },
    {
      path: '/mcp-access-token',
      name: 'MCPAccessTokens',
      component: () => import('@/views/auth/MCPAccessTokensPage.vue'),
      meta: { menuKey: 'mcpAccessTokens' },
    },
    {
      path: '/settings',
      name: 'Settings',
      component: () => import('@/views/settings/Settings.vue'),
      meta: { menuKey: 'settings', permission: PERMISSIONS.SETTING_READ },
    },
    // Project-scoped routes (33 routes under /p/:projectId)
    {
      path: '/p/:projectId',
      meta: { projectScoped: true },
      children: [
        {
          path: '',
          name: 'Home',
          component: () => import('@/views/home/Home.vue'),
          meta: { titleKey: 'home.pageTitle', menuKey: 'home' },
        },
        {
          path: 'assistant',
          name: 'Assistant',
          component: () => import('@/views/assistant/AssistantPage.vue'),
          meta: { menuKey: 'assistant', permission: PERMISSIONS.DIALOGUE_READ },
        },
        {
          path: 'environment',
          name: 'Environment',
          component: () => import('@/views/environment/EnvironmentPage.vue'),
          meta: { menuKey: 'environment' },
        },
        // application / version / service / deployment / gateway / dns / route
        {
          path: 'applications',
          name: 'Applications',
          component: () => import('@/views/application/ApplicationPage.vue'),
          meta: { menuKey: 'applications' },
        },
        {
          path: 'application/:id',
          name: 'ApplicationDetail',
          component: () => import('@/views/application/ApplicationDetail.vue'),
          meta: { menuKey: 'applications' },
        },
        {
          path: 'versions',
          name: 'Versions',
          component: () => import('@/views/application/VersionsPage.vue'),
          meta: { menuKey: 'applications' },
        },
        {
          path: 'version/:versionId/component/:componentId',
          name: 'VersionComponentDetail',
          component: () => import('@/views/application/VersionComponentDetail.vue'),
          meta: { menuKey: 'applications' },
        },
        {
          path: 'version/:id',
          name: 'VersionDetail',
          component: () => import('@/views/application/VersionDetail.vue'),
          meta: { menuKey: 'applications' },
        },
        {
          path: 'services',
          name: 'Services',
          component: () => import('@/views/service/ServicePage.vue'),
          meta: { menuKey: 'services' },
        },
        {
          path: 'service/:id',
          name: 'ServiceDetail',
          component: () => import('@/views/service/ServiceDetail.vue'),
          meta: { menuKey: 'services' },
        },
        {
          path: 'service/:id/component/:componentId',
          name: 'ServiceComponentDetail',
          component: () => import('@/views/service/ServiceComponentDetail.vue'),
          meta: { menuKey: 'services' },
        },
        {
          path: 'dns',
          name: 'DNS',
          component: () => import('@/views/dns/DNSPage.vue'),
          meta: { menuKey: 'dns' },
        },
        {
          path: 'dns/domains',
          name: 'DNSDomains',
          component: () => import('@/views/dns/DNSDomainsPage.vue'),
          meta: { menuKey: 'dns' },
        },
        {
          path: 'gateway',
          name: 'Gateway',
          component: () => import('@/views/gateway/GatewayDetail.vue'),
          meta: { menuKey: 'gateway' },
        },
        {
          path: 'deployments',
          name: 'Deployments',
          component: () => import('@/views/deployment/DeploymentPage.vue'),
          meta: { menuKey: 'deployments' },
        },
        {
          path: 'deployment/:id',
          name: 'DeploymentDetail',
          component: () => import('@/views/deployment/DeploymentDetail.vue'),
          meta: { menuKey: 'deployments' },
        },
        {
          path: 'routes',
          name: 'Route',
          component: () => import('@/views/route/RoutePage.vue'),
          meta: { menuKey: 'route' },
        },
        {
          path: 'route/traefik',
          name: 'TraefikRoutes',
          component: () => import('@/views/route/TraefikRoutePage.vue'),
          meta: { menuKey: 'traefikroutes' },
        },
        {
          path: 'route/:id',
          name: 'RouteDetail',
          component: () => import('@/views/route/RouteDetail.vue'),
          meta: { menuKey: 'route' },
        },
        // credential / repository / artifact / pipeline / pipeline_run
        {
          path: 'repository-credential',
          name: 'Credentials',
          component: () => import('@/views/credential/CredentialPage.vue'),
          meta: { menuKey: 'credentials' },
        },
        {
          path: 'repository-credential/:id',
          name: 'CredentialDetail',
          component: () => import('@/views/credential/CredentialDetail.vue'),
          props: (route) => ({ id: String(route.params.id ?? '') }),
          meta: { menuKey: 'credentials' },
        },
        {
          path: 'pipeline',
          name: 'Pipelines',
          component: () => import('@/views/pipeline/PipelinePage.vue'),
          meta: { menuKey: 'pipelines' },
        },
        {
          path: 'pipeline-stage',
          name: 'PipelineStages',
          component: () => import('@/views/pipeline/PipelineStagePage.vue'),
          meta: { menuKey: 'pipelinestages' },
        },
        {
          path: 'pipeline-stage/:id',
          name: 'PipelineStageDetail',
          component: () => import('@/views/pipeline/PipelineStageDetail.vue'),
          meta: { menuKey: 'pipelinestages' },
        },
        {
          path: 'pipeline/snapshot/:id',
          name: 'PipelineSnapshotDetail',
          component: () => import('@/views/pipeline/PipelineSnapshotDetail.vue'),
          meta: { menuKey: 'pipelines' },
        },
        {
          path: 'pipeline/:id',
          name: 'PipelineDetail',
          component: () => import('@/views/pipeline/PipelineDetail.vue'),
          meta: { menuKey: 'pipelines' },
        },
        {
          path: 'repository',
          name: 'Repositories',
          component: () => import('@/views/repository/RepositoryPage.vue'),
          meta: { menuKey: 'repository' },
        },
        {
          path: 'repository/:id',
          name: 'RepositoryDetail',
          component: () => import('@/views/repository/RepositoryDetail.vue'),
          meta: { menuKey: 'repository' },
        },
        {
          path: 'artifact-registry',
          name: 'ArtifactRegistries',
          component: () => import('@/views/artifact_registry/ArtifactRegistryPage.vue'),
          meta: { menuKey: 'artifact-registries' },
        },
        {
          path: 'artifact-registry/:id',
          name: 'ArtifactRegistryDetail',
          component: () => import('@/views/artifact_registry/ArtifactRegistryDetail.vue'),
          props: (route) => ({ id: String(route.params.id ?? '') }),
          meta: { menuKey: 'artifact-registries' },
        },
        {
          path: 'artifact',
          name: 'Artifacts',
          component: () => import('@/views/artifact/ArtifactPage.vue'),
          meta: { menuKey: 'artifacts' },
        },
        {
          path: 'artifact/:id',
          name: 'ArtifactDetail',
          component: () => import('@/views/artifact/ArtifactDetail.vue'),
          meta: { menuKey: 'artifacts' },
        },
        {
          path: 'pipeline-run',
          name: 'PipelineRuns',
          component: () => import('@/views/pipeline_run/PipelineRunPage.vue'),
          meta: { menuKey: 'pipelineruns' },
        },
        {
          path: 'pipeline-run/:id',
          name: 'PipelineRunDetail',
          component: () => import('@/views/pipeline_run/PipelineRunDetail.vue'),
          meta: { menuKey: 'pipelineruns' },
        },
      ],
    },
  ],
});

export function updateDocumentTitle(route: { path: string; meta: Record<string, unknown> }): void {
  if (typeof document === 'undefined') {
    return;
  }
  const scope = getNavigationScope(route.path);
  const menuKey = typeof route.meta.menuKey === 'string' ? route.meta.menuKey : '';
  const navigationTitle =
    scope && scope !== 'home'
      ? getSecondaryNavigationTitle(scope, menuKey, (key) => i18n.global.t(key))
      : null;
  const titleKey = typeof route.meta.titleKey === 'string' ? route.meta.titleKey : '';
  const resolvedTitle = navigationTitle || (titleKey ? i18n.global.t(titleKey) : 'Pomelo Orbit');
  document.title = `${resolvedTitle} - Pomelo Orbit`;
}

onLocaleChange(() => {
  if (router.currentRoute.value.matched.length > 0) {
    updateDocumentTitle(router.currentRoute.value);
  }
});

// Route guard for authentication, permission checks, and URL-scoped project resolution.
router.beforeEach(async (to, from, next) => {
  if (to.meta.public) {
    next();
    return;
  }

  const authStore = useAuthStore();
  authStore.syncToken();
  if (!authStore.isAuthenticated) {
    const redirect = resolveLoginRedirect(router, to.fullPath);
    next({ name: 'Login', query: redirect === '/' ? {} : { redirect } });
    return;
  }

  if (!authStore.user) {
    try {
      await authStore.fetchUser();
    } catch (error) {
      if (authStore.isAuthenticated) {
        useToast().error(
          error instanceof Error && error.message
            ? error.message
            : i18n.global.t('login.fetchUserFailed')
        );
        next(false);
        return;
      }
    }
    if (!authStore.user) {
      if (authStore.isAuthenticated) {
        useToast().error(i18n.global.t('login.authStateChanged'));
        next(false);
        return;
      }
      const redirect = resolveLoginRedirect(router, to.fullPath);
      next({ name: 'Login', query: redirect === '/' ? {} : { redirect } });
      return;
    }
  }

  const permission = to.meta.permission;
  if (typeof permission === 'string' && !authStore.hasPermission(permission)) {
    next({ name: 'Forbidden', query: { from: to.fullPath } });
    return;
  }

  const projectStore = useProjectStore();
  try {
    await projectStore.ensureProjectsLoaded(authStore.user.id);
  } catch (error) {
    useToast().error(
      error instanceof Error && error.message ? error.message : i18n.global.t('project.loadFailed')
    );
    if (from.matched.length > 0) {
      next(false);
      return;
    }
    if (to.name === 'Projects') {
      next();
      return;
    }
    next({ name: 'Projects', replace: true });
    return;
  }

  const activeProjects = projectStore.activeProjects;
  const fallbackProjectId =
    projectStore.activeProjectId &&
    activeProjects.some((project) => project.id === projectStore.activeProjectId)
      ? projectStore.activeProjectId
      : (activeProjects[0]?.id ?? null);

  if (to.path === '/') {
    if (fallbackProjectId) {
      next({ path: projectPath(fallbackProjectId), replace: true });
      return;
    }
    next({ name: 'Projects', replace: true });
    return;
  }

  if (to.meta.projectScoped) {
    const routeProjectId = typeof to.params.projectId === 'string' ? to.params.projectId : '';
    const isRouteProjectActive = activeProjects.some((project) => project.id === routeProjectId);
    if (!isRouteProjectActive) {
      if (!fallbackProjectId) {
        next({ name: 'Projects', replace: true });
        return;
      }
      const fallbackTarget =
        resolveProjectSwitchTarget(to, fallbackProjectId) ?? projectPath(fallbackProjectId);
      if (typeof fallbackTarget === 'string') {
        next({ path: fallbackTarget, replace: true });
      } else {
        next({ ...fallbackTarget, replace: true });
      }
      return;
    }
    if (projectStore.activeProjectId !== routeProjectId) {
      projectStore.setActiveProject(routeProjectId);
    }
  }

  next();
});

router.afterEach((to, _from, failure) => {
  if (!failure) {
    updateDocumentTitle(to);
  }
});

export default router;
