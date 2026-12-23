import { describe, expect, it } from 'vitest';
import { PERMISSIONS } from '@/constants/permissions';
import {
  getNavigationScope,
  getPrimaryNavigationKey,
  getSecondaryNavigationTitle,
  resolvePrimaryNavigation,
  resolveProjectSwitchTarget,
  resolveSecondaryNavigation,
} from './navigation';

describe('domain navigation declarations', () => {
  it('classifies assistant primary key', () => {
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
    ['/p/proj-1/dns/domains', 'deployment'],
    ['/p/proj-1/route/traefik', 'deployment'],
    ['/p/proj-1/assistant', 'assistant'],
    ['/gateway', null],
  ] as const)('classifies %s as the %s scope', (path, scope) => {
    expect(getNavigationScope(path)).toBe(scope);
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

  it('keeps project environment accessible without system settings permission', () => {
    const t = (key: string) => key;
    const withoutSettings = resolveSecondaryNavigation('settings', {
      t,
      hasPermission: () => false,
      projectId: 'proj-1',
    });
    const projectKeysWithout = withoutSettings
      .find((entry) => entry.key === 'project')
      ?.children.map((child) => child.key);
    const adminKeysWithout = withoutSettings
      .find((entry) => entry.key === 'admin')
      ?.children.map((child) => child.key);
    expect(projectKeysWithout).toContain('environment');
    expect(adminKeysWithout).not.toContain('settings');

    const withSettings = resolveSecondaryNavigation('settings', {
      t,
      hasPermission: (permission) => permission === PERMISSIONS.SETTING_READ,
      projectId: 'proj-1',
    });
    const adminKeysWith = withSettings
      .find((entry) => entry.key === 'admin')
      ?.children.map((child) => child.key);
    expect(adminKeysWith).toContain('settings');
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
        makeRoute(
          '/p/proj-1/dns/domains',
          { projectId: 'proj-1' },
          { projectScoped: true, menuKey: 'dns' }
        ),
        'proj-2'
      )
    ).toBe('/p/proj-2/dns/domains');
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
