// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { RoleResp } from '@/gen/proto/orbit/v1/role/role';
import i18n from '@/i18n';
import RolePermissionsCard from './RolePermissionsCard.vue';

vi.mock('@/components/ui/DetailInfoCard.vue', () => ({
  default: (props: Record<string, unknown>, { slots }: SetupContext) =>
    h('section', { 'data-editable': String(Boolean(props.editable)) }, slots.default?.()),
}));

vi.mock('@/components/ui/AppLoadingState.vue', () => ({
  default: () => h('div', { 'data-testid': 'loading' }, 'loading'),
}));

vi.mock('@/components/ui/AppBadge.vue', () => ({
  default: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('span', { 'data-testid': 'badge' }, slots.default?.()),
}));

function makeRole(permissionCodes: string[]): RoleResp {
  return {
    id: 'role-1',
    code: 'admin',
    name: 'Admin',
    description: '',
    created_at: '2026-12-17T00:00:00Z',
    updated_at: '2026-12-17T00:00:00Z',
    permission_codes: permissionCodes,
  };
}

describe('RolePermissionsCard', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    unmount?.();
    unmount = undefined;
    container.remove();
  });

  function mountCard(initial: {
    role?: RoleResp;
    loading?: boolean;
    error?: string;
    editable?: boolean;
  }) {
    const state = reactive({ loading: false, error: '', editable: true, ...initial });
    const app = createApp({
      render: () =>
        h(RolePermissionsCard, {
          role: state.role,
          loading: state.loading,
          error: state.error,
          editable: state.editable,
          disabled: false,
          permissionName: (code: string) => `Label:${code}`,
        }),
    });
    app.use(i18n);
    app.mount(container);
    unmount = () => app.unmount();
    return { state };
  }

  it('shows loading state without flashing noData, renders alert on error, and renders empty or badges cleanly', async () => {
    const { state } = mountCard({ loading: true });
    await nextTick();
    expect(container.querySelector('[data-testid="loading"]')).not.toBeNull();
    expect(container.textContent).not.toContain(i18n.global.t('common.noData'));

    state.loading = false;
    state.error = 'load failed';
    await nextTick();
    expect(container.querySelector('[role="alert"]')?.textContent).toContain('load failed');

    state.error = '';
    state.role = makeRole([]);
    await nextTick();
    expect(container.textContent).toContain(i18n.global.t('common.noData'));

    state.role = makeRole(['role:read', 'role:write']);
    await nextTick();
    const badges = Array.from(container.querySelectorAll('[data-testid="badge"]')).map((el) =>
      el.textContent?.trim()
    );
    expect(badges).toEqual(['Label:role:read', 'Label:role:write']);
  });
});
