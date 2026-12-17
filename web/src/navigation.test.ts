import { describe, expect, it } from 'vitest';
import { PERMISSIONS } from '@/constants/permissions';
import {
  getNavigationScope,
  getPrimaryNavigationKey,
  getProjectSwitchListPath,
  getSecondaryNavigationTitle,
  primaryNavigation,
  resolvePrimaryNavigation,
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
    expect(getPrimaryNavigationKey('/assistant')).toBe('assistant');
  });

  it('requires dialogue read permission for assistant navigation', () => {
    const t = (key: string) => key;
    expect(
      resolvePrimaryNavigation({ t, hasPermission: () => false }).map((item) => item.key)
    ).toEqual(['pipeline', 'deployment', 'settings']);
    expect(
      resolvePrimaryNavigation({
        t,
        hasPermission: (permission) => permission === PERMISSIONS.DIALOGUE_READ,
      }).map((item) => item.key)
    ).toEqual(['assistant', 'pipeline', 'deployment', 'settings']);
    expect(resolveSecondaryNavigation('assistant', { t, hasPermission: () => false })).toEqual([]);
    expect(
      resolveSecondaryNavigation('assistant', {
        t,
        hasPermission: (permission) => permission === PERMISSIONS.DIALOGUE_READ,
      })[0].path
    ).toBe('/assistant');
  });

  it.each([
    ['/', 'home'],
    ['/projects', 'settings'],
    ['/users', 'settings'],
    ['/mcp-access-token', 'settings'],
    ['/settings', 'settings'],
    ['/environment', 'settings'],
    ['/pipeline/example', 'pipeline'],
    ['/artifact-registry', 'pipeline'],
    ['/artifact-registry/example', 'pipeline'],
    ['/artifact', 'pipeline'],
    ['/artifact/example', 'pipeline'],
    ['/application/example', 'deployment'],
    ['/gateway', 'deployment'],
    ['/dns', 'deployment'],
    ['/route/traefik', 'deployment'],
    ['/assistant', 'assistant'],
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

  it('resolves detail routes back to their list path on project switch', () => {
    const makeRoute = (path: string, params: Record<string, string>, menuKey?: string) =>
      ({
        path,
        params,
        meta: menuKey ? { menuKey } : {},
      }) as Parameters<typeof getProjectSwitchListPath>[0];

    expect(
      getProjectSwitchListPath(makeRoute('/repository/repo-1', { id: 'repo-1' }, 'repository'))
    ).toBe('/repository');
    expect(
      getProjectSwitchListPath(makeRoute('/deployment/dep-1', { id: 'dep-1' }, 'deployments'))
    ).toBe('/deployments');
    expect(getProjectSwitchListPath(makeRoute('/repository', {}, 'repository'))).toBeNull();
    expect(getProjectSwitchListPath(makeRoute('/unknown/1', { id: '1' }, 'repository'))).toBeNull();
    expect(getProjectSwitchListPath(makeRoute('/repository/1', { id: '1' }, 'missing'))).toBeNull();
  });
});
