import { describe, expect, it } from 'vitest';
import { PERMISSIONS } from '@/constants/permissions';
import {
  getNavigationScope,
  getPrimaryNavigationKey,
  getSecondaryNavigationTitle,
  primaryNavigation,
  resolvePrimaryNavigation,
  resolveProjectSwitchTarget,
  resolveSecondaryNavigation,
  secondaryNavigation,
} from './navigation';

describe('domain navigation declarations', () => {
  it('places the assistant first in primary navigation', () => {
    expect(primaryNavigation).toEqual([
      expect.objectContaining({ key: 'assistant', path: '/assistant', labelKey: 'nav.assistant' }),
      expect.objectContaining({ key: 'pipeline', path: '/repository' }),
      expect.objectContaining({ key: 'deployment', path: '/applications' }),
      expect.objectContaining({
        key: 'settings',
        labelKey: 'nav.systemManagement',
        path: '/projects',
      }),
    ]);
    expect(getPrimaryNavigationKey('/p/proj-1/assistant')).toBe('assistant');
  });

  it('requires dialogue read permission for assistant navigation', () => {
    const t = (key: string) => key;
    expect(
      resolvePrimaryNavigation({ t, hasPermission: () => false, projectId: 'proj-1' }).map(
        (item) => item.key
      )
    ).toEqual(['pipeline', 'deployment', 'settings']);
    expect(
      resolvePrimaryNavigation({
        t,
        hasPermission: (permission) => permission === PERMISSIONS.DIALOGUE_READ,
        projectId: 'proj-1',
      }).map((item) => item.key)
    ).toEqual(['assistant', 'pipeline', 'deployment', 'settings']);
    expect(
      resolveSecondaryNavigation('assistant', {
        t,
        hasPermission: () => false,
        projectId: 'proj-1',
      })
    ).toEqual([]);
    expect(
      resolveSecondaryNavigation('assistant', {
        t,
        hasPermission: (permission) => permission === PERMISSIONS.DIALOGUE_READ,
        projectId: 'proj-1',
      })[0].path
    ).toBe('/p/proj-1/assistant');
    expect(
      resolvePrimaryNavigation({
        t,
        hasPermission: (permission) => permission === PERMISSIONS.DIALOGUE_READ,
        projectId: null,
      }).map((item) => item.path)
    ).toEqual(['/projects', '/projects', '/projects', '/projects']);
  });

  it.each([
    ['/p/proj-1', 'home'],
    ['/p/proj-1/', 'home'],
    ['/projects', 'settings'],
    ['/users', 'settings'],
    ['/mcp-access-token', 'settings'],
    ['/settings', 'settings'],
    ['/p/proj-1/environment', 'settings'],
    ['/p/proj-1/pipeline/example', 'pipeline'],
    ['/p/proj-1/artifact-registry', 'pipeline'],
    ['/p/proj-1/artifact-registry/example', 'pipeline'],
    ['/p/proj-1/artifact', 'pipeline'],
    ['/p/proj-1/artifact/example', 'pipeline'],
    ['/p/proj-1/application/example', 'deployment'],
    ['/p/proj-1/gateway', 'deployment'],
    ['/p/proj-1/dns', 'deployment'],
    ['/p/proj-1/route/traefik', 'deployment'],
    ['/p/proj-1/assistant', 'assistant'],
    ['/gateway', null],
  ] as const)('classifies %s as the %s scope', (path, scope) => {
    expect(getNavigationScope(path)).toBe(scope);
  });

  it('groups continuous integration entries into code and pipeline', () => {
    expect(secondaryNavigation.pipeline).toEqual([
      expect.objectContaining({
        key: 'code',
        children: [
          expect.objectContaining({ key: 'repository', path: '/repository' }),
          expect.objectContaining({ key: 'artifact-registries', path: '/artifact-registry' }),
          expect.objectContaining({ key: 'artifacts', path: '/artifact' }),
          expect.objectContaining({ key: 'credentials', path: '/repository-credential' }),
        ],
      }),
      expect.objectContaining({
        key: 'pipeline',
        children: [
          expect.objectContaining({ key: 'pipelines', path: '/pipeline' }),
          expect.objectContaining({ key: 'pipelinestages', path: '/pipeline-stage' }),
          expect.objectContaining({ key: 'pipelineruns', path: '/pipeline-run' }),
        ],
      }),
    ]);
  });

  it('groups continuous deployment entries into delivery and ingress flows', () => {
    expect(secondaryNavigation.deployment).toEqual([
      expect.objectContaining({
        key: 'delivery',
        children: [
          expect.objectContaining({ key: 'applications', path: '/applications' }),
          expect.objectContaining({ key: 'services', path: '/services' }),
          expect.objectContaining({ key: 'deployments', path: '/deployments' }),
        ],
      }),
      expect.objectContaining({
        key: 'ingress',
        children: [
          expect.objectContaining({ key: 'gateway', path: '/gateway' }),
          expect.objectContaining({ key: 'dns', path: '/dns' }),
          expect.objectContaining({ key: 'route', path: '/routes' }),
          expect.objectContaining({ key: 'traefikroutes', path: '/route/traefik' }),
        ],
      }),
    ]);
  });

  it('builds continuous integration and deployment titles from the selected menu path', () => {
    const labels: Record<string, string> = {
      'nav.groups.code': '集成资源',
      'nav.repositories': '代码仓库',
      'nav.groups.ingress': '网络接入',
      'nav.gateway': '网关',
      'nav.groups.project': '项目',
      'nav.groups.admin': '系统管理',
      'nav.settings': '系统设置',
      'nav.environment': '环境',
    };
    const t = (key: string) => labels[key] || key;

    expect(getSecondaryNavigationTitle('pipeline', 'repository', t)).toBe('集成资源 代码仓库');
    expect(getSecondaryNavigationTitle('deployment', 'gateway', t)).toBe('网络接入 网关');
    expect(getSecondaryNavigationTitle('settings', 'settings', t)).toBe('系统管理 系统设置');
    expect(getSecondaryNavigationTitle('settings', 'environment', t)).toBe('项目 环境');
    expect(getSecondaryNavigationTitle('pipeline', 'missing', t)).toBeNull();
  });

  it('groups project resources before system management entries', () => {
    expect(secondaryNavigation.settings).toEqual([
      expect.objectContaining({
        key: 'project',
        children: [
          expect.objectContaining({ key: 'projects', path: '/projects' }),
          expect.objectContaining({ key: 'environment', path: '/environment' }),
        ],
      }),
      expect.objectContaining({
        key: 'admin',
        children: [
          expect.objectContaining({ key: 'users', path: '/users' }),
          expect.objectContaining({ key: 'roles', path: '/roles' }),
          expect.objectContaining({ key: 'loginhistory', path: '/login-history' }),
          expect.objectContaining({ key: 'mcpAccessTokens', path: '/mcp-access-token' }),
          expect.objectContaining({ key: 'settings', path: '/settings' }),
        ],
      }),
    ]);
  });

  it('keeps project environment accessible without system settings permission', () => {
    const projectNavigation = secondaryNavigation.settings.find((entry) => entry.key === 'project');
    const adminNavigation = secondaryNavigation.settings.find((entry) => entry.key === 'admin');
    const environment = projectNavigation?.children.find((entry) => entry.key === 'environment');
    const settings = adminNavigation?.children.find((entry) => entry.key === 'settings');
    expect(environment?.permission).toBeUndefined();
    expect(settings?.permission).toBe(PERMISSIONS.SETTING_READ);
  });

  it('resolves project switch targets for detail, list, initialization, and global routes', () => {
    const makeRoute = (
      path: string,
      params: Record<string, string>,
      meta: Record<string, unknown> = {}
    ) =>
      ({
        path,
        params,
        meta,
      }) as Parameters<typeof resolveProjectSwitchTarget>[0];

    expect(
      resolveProjectSwitchTarget(
        makeRoute(
          '/p/proj-1/repository/repo-1',
          { projectId: 'proj-1', id: 'repo-1' },
          { projectScoped: true, menuKey: 'repository' }
        ),
        'proj-2'
      )
    ).toBe('/p/proj-2/repository');
    expect(
      resolveProjectSwitchTarget(
        makeRoute(
          '/p/proj-1/deployment/dep-1',
          { projectId: 'proj-1', id: 'dep-1' },
          { projectScoped: true, menuKey: 'deployments' }
        ),
        'proj-2'
      )
    ).toBe('/p/proj-2/deployments');
    expect(
      resolveProjectSwitchTarget(
        makeRoute(
          '/p/proj-1/repository',
          { projectId: 'proj-1' },
          { projectScoped: true, menuKey: 'repository' }
        ),
        'proj-2'
      )
    ).toBe('/p/proj-2/repository');
    expect(
      resolveProjectSwitchTarget(
        makeRoute('/p/proj-1', { projectId: 'proj-1' }, { projectScoped: true }),
        'proj-2'
      )
    ).toBe('/p/proj-2');
    expect(
      resolveProjectSwitchTarget(
        makeRoute(
          '/p/proj-1/gateway',
          { projectId: 'proj-1' },
          { projectScoped: true, menuKey: 'gateway' }
        ),
        'proj-2'
      )
    ).toBe('/p/proj-2/gateway');
    expect(
      resolveProjectSwitchTarget(
        makeRoute('/project/proj-1/initialization', { id: 'proj-1' }, { menuKey: 'projects' }),
        'proj-2'
      )
    ).toEqual({
      name: 'ProjectInitialization',
      params: { id: 'proj-2' },
    });
    expect(
      resolveProjectSwitchTarget(makeRoute('/projects', {}, { menuKey: 'projects' }), 'proj-2')
    ).toBeNull();
    expect(
      resolveProjectSwitchTarget(
        makeRoute(
          '/p/proj-1/unknown/1',
          { projectId: 'proj-1', id: '1' },
          { projectScoped: true, menuKey: 'missing' }
        ),
        'proj-2'
      )
    ).toBe('/p/proj-2');
  });
});
