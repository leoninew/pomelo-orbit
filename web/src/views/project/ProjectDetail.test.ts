// @vitest-environment happy-dom
import { createPinia, setActivePinia } from 'pinia';
import { createApp, h, nextTick, ref, type FunctionalComponent, type SetupContext } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { projectApi } from '@/api/project/project';
import { userApi } from '@/api/user/user';
import type { ProjectMemberResp, ProjectResp } from '@/gen/proto/orbit/v1/project/project';
import i18n from '@/i18n';
import ProjectDetail from './ProjectDetail.vue';

const { routerPush, toastSuccess, toastError } = vi.hoisted(() => ({
  routerPush: vi.fn(),
  toastSuccess: vi.fn(),
  toastError: vi.fn(),
}));

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return {
    ...actual,
    useRouter: () => ({
      push: routerPush,
    }),
  };
});

vi.mock('@/utils/request', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/utils/request')>();
  return {
    ...actual,
    default: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
    remoteRequestConfig: vi.fn((config: Record<string, unknown>) => config),
  };
});

vi.mock('@/api/project/project', () => ({
  projectApi: {
    get: vi.fn(),
    listMembers: vi.fn(),
    addMember: vi.fn(),
    removeMember: vi.fn(),
    exportHandover: vi.fn(),
    update: vi.fn(),
    deprecate: vi.fn(),
    restore: vi.fn(),
    delete: vi.fn(),
    list: vi.fn(),
  },
}));

vi.mock('@/api/user/user', () => ({
  userApi: {
    list: vi.fn(),
  },
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: toastSuccess,
    error: toastError,
  }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean; title?: string }, { slots }: SetupContext) =>
    props.open
      ? h('div', { 'data-dialog': props.title }, [slots.default?.(), slots.footer?.()])
      : null,
}));

vi.mock('@/components/ui/ComboboxSelect.vue', () => ({
  default: () => h('div', { 'data-combobox': 'true' }),
}));

vi.mock('@/components/ui/AppTableTime.vue', () => ({
  default: (props: { time?: string }) => h('span', props.time ?? ''),
}));

const RouterLinkStub: FunctionalComponent = (_, { slots }) => h('a', slots.default?.());

function makeProject(id: string, name: string): ProjectResp {
  return {
    id,
    name,
    code: id,
    is_active: true,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  };
}

function makeMember(id: string, username: string): ProjectMemberResp {
  return {
    id,
    username,
    email: `${username}@example.com`,
    status: 'enabled',
    auth_source: 'local',
    last_login_at: '',
  };
}

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

function mountDetail(initialId = 'p1') {
  const pinia = createPinia();
  setActivePinia(pinia);
  const projectId = ref(initialId);
  const container = document.createElement('div');
  document.body.appendChild(container);
  const app = createApp({
    render: () => h(ProjectDetail, { id: projectId.value }),
  });
  app.use(pinia);
  app.use(i18n);
  app.component('RouterLink', RouterLinkStub);
  app.mount(container);
  return {
    container,
    projectId,
    unmount() {
      app.unmount();
      container.remove();
    },
  };
}

describe('ProjectDetail', () => {
  beforeEach(() => {
    localStorage.clear();
    routerPush.mockReset();
    toastSuccess.mockReset();
    toastError.mockReset();
    vi.mocked(projectApi.get).mockReset();
    vi.mocked(projectApi.listMembers).mockReset();
    vi.mocked(userApi.list).mockReset();
  });

  it('decouples members loading from userApi.list and survives 403 when opening add-member modal', async () => {
    vi.mocked(projectApi.get).mockResolvedValueOnce(makeProject('p1', 'Project One'));
    vi.mocked(projectApi.listMembers).mockResolvedValueOnce({
      items: [makeMember('u1', 'alice')],
    });
    vi.mocked(userApi.list).mockRejectedValueOnce(new Error('Forbidden'));

    const view = mountDetail('p1');
    await flush();

    expect(view.container.textContent).toContain('alice');
    expect(userApi.list).not.toHaveBeenCalled();

    const addBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('common.add'))
    );
    addBtn?.click();
    await flush();

    expect(userApi.list).toHaveBeenCalledTimes(1);
    expect(view.container.textContent).toContain('alice');
    expect(view.container.querySelector('[role="alert"]')?.textContent).toContain('Forbidden');
    view.unmount();
  });

  it('resets dialogs and reloads when props.id changes', async () => {
    vi.mocked(projectApi.get)
      .mockResolvedValueOnce(makeProject('p1', 'Project One'))
      .mockResolvedValueOnce(makeProject('p2', 'Project Two'));
    vi.mocked(projectApi.listMembers)
      .mockResolvedValueOnce({ items: [makeMember('u1', 'alice')] })
      .mockResolvedValueOnce({ items: [makeMember('u2', 'bob')] });
    vi.mocked(userApi.list).mockResolvedValue({ items: [] } as never);

    const view = mountDetail('p1');
    await flush();

    const deprecateBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('project.deprecate'))
    );
    deprecateBtn?.click();
    await nextTick();
    expect(
      view.container.querySelector(`[data-dialog="${i18n.global.t('project.deprecateProject')}"]`)
    ).not.toBeNull();

    view.projectId.value = 'p2';
    await flush();

    expect(
      view.container.querySelector(`[data-dialog="${i18n.global.t('project.deprecateProject')}"]`)
    ).toBeNull();
    expect(view.container.textContent).toContain('Project Two');
    expect(view.container.textContent).toContain('bob');
    expect(view.container.textContent).not.toContain('alice');
    view.unmount();
  });

  it('shows retryable error state and disables write actions when project load fails', async () => {
    vi.mocked(projectApi.get).mockRejectedValueOnce(new Error('Project load failed'));
    vi.mocked(projectApi.listMembers).mockResolvedValueOnce({ items: [] });

    const view = mountDetail('p1');
    await flush();

    expect(view.container.querySelector('[role="alert"]')?.textContent).toContain(
      'Project load failed'
    );
    const exportBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('project.exportHandover'))
    ) as HTMLButtonElement | undefined;
    expect(exportBtn?.disabled).toBe(true);

    vi.mocked(projectApi.get).mockResolvedValueOnce(makeProject('p1', 'Recovered'));
    const retryBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('common.retry'))
    );
    retryBtn?.click();
    await flush();

    expect(view.container.textContent).toContain('Recovered');
    view.unmount();
  });
});
