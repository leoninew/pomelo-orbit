// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type SetupContext } from 'vue';
import { describe, expect, it, vi } from 'vitest';
import type { UserResp } from '@/gen/proto/orbit/v1/user/user';
import i18n from '@/i18n';
import UserRolesCard from './UserRolesCard.vue';

vi.mock('reka-ui', () => ({
  TabsRoot: (props: { modelValue?: string; 'model-value'?: string }, { slots }: SetupContext) =>
    h(
      'div',
      { 'data-active-tab': props.modelValue ?? props['model-value'] ?? '' },
      slots.default?.()
    ),
  TabsList: (_: unknown, { slots }: SetupContext) => h('div', slots.default?.()),
  TabsTrigger: (props: { value?: string }, { slots }: SetupContext) =>
    h('button', { type: 'button', 'data-tab-trigger': props.value }, slots.default?.()),
  TabsContent: (props: { value?: string }, { slots }: SetupContext) =>
    h('div', { 'data-tab-content': props.value }, slots.default?.()),
}));

function makeUser(roleItems: UserResp['role_items']): UserResp {
  return {
    id: 'u1',
    username: 'alice',
    email: 'alice@example.com',
    status: 'enabled',
    auth_source: 'local',
    created_at: '',
    updated_at: '',
    last_login_at: '',
    roles: [],
    role_items: roleItems,
    permissions: [],
  };
}

function mountCard(initial: { user?: UserResp; loading?: boolean; error?: string }) {
  const state = reactive({ ...initial });
  const container = document.createElement('div');
  document.body.appendChild(container);
  const app = createApp({
    render: () =>
      h(UserRolesCard, {
        user: state.user,
        loading: state.loading ?? false,
        error: state.error ?? '',
        editable: true,
        disabled: false,
      }),
  });
  app.use(i18n);
  app.mount(container);
  return {
    container,
    state,
    unmount() {
      app.unmount();
      container.remove();
    },
  };
}

describe('UserRolesCard', () => {
  it('syncs controlled TabsRoot value when user or role_items change and does not flash noData while loading', async () => {
    const view = mountCard({ user: undefined, loading: true });
    expect(view.container.textContent).not.toContain(i18n.global.t('common.noData'));

    view.state.loading = false;
    view.state.user = makeUser([
      { id: 'r1', code: 'admin', name: 'Admin', permission_codes: ['user:read'] },
      { id: 'r2', code: 'ops', name: 'Ops', permission_codes: ['service:read'] },
    ]);
    await nextTick();
    expect(view.container.querySelector('[data-active-tab]')?.getAttribute('data-active-tab')).toBe(
      'r1'
    );

    // Remove r1 -> active tab automatically switches to r2 instead of going blank
    view.state.user = makeUser([
      { id: 'r2', code: 'ops', name: 'Ops', permission_codes: ['service:read'] },
    ]);
    await nextTick();
    expect(view.container.querySelector('[data-active-tab]')?.getAttribute('data-active-tab')).toBe(
      'r2'
    );

    // Error state shows alert instead of noData
    view.state.user = undefined;
    view.state.error = 'Failed to load user';
    await nextTick();
    expect(view.container.querySelector('[role="alert"]')?.textContent).toContain(
      'Failed to load user'
    );
    expect(view.container.textContent).not.toContain(i18n.global.t('common.noData'));
    view.unmount();
  });
});
