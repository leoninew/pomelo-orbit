// @vitest-environment happy-dom
import { createPinia, setActivePinia } from 'pinia';
import { createApp, h, nextTick, type FunctionalComponent, type SetupContext } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { repositoryApi } from '@/api/repository/repository';
import type { RepositoryResp } from '@/gen/proto/orbit/v1/repository/repository';
import i18n from '@/i18n';
import { useProjectStore } from '@/stores/project';
import RepositoryPage from './RepositoryPage.vue';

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
  };
});

vi.mock('reka-ui', () => ({
  ToolbarRoot: (_: unknown, { slots }: SetupContext) =>
    h('div', { 'data-toolbar': 'true' }, slots.default?.()),
}));

vi.mock('@/api/repository/repository', () => ({
  repositoryApi: {
    list: vi.fn(),
    create: vi.fn(),
    update: vi.fn(),
    delete: vi.fn(),
  },
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: toastSuccess,
    error: toastError,
  }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (
    props: { open?: boolean; title?: string; 'onUpdate:open'?: (open: boolean) => void },
    { slots }: SetupContext
  ) =>
    props.open
      ? h('div', { 'data-dialog': props.title }, [slots.default?.(), slots.footer?.()])
      : null,
}));

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: (props: {
    id?: string;
    modelValue?: string | number;
    'model-value'?: string | number;
    'onUpdate:modelValue'?: (value: string) => void;
  }) =>
    h('select', {
      id: props.id,
      value: props.modelValue ?? props['model-value'] ?? '',
      onChange: (event: Event) =>
        props['onUpdate:modelValue']?.((event.target as HTMLSelectElement).value),
    }),
}));

vi.mock('@/components/repository/RepositoryCredentialSelect.vue', () => ({
  default: () => h('div', { 'data-credential-select': 'true' }),
}));

vi.mock('@/components/ui/AppTableTime.vue', () => ({
  default: (props: { time?: string }) => h('span', props.time ?? ''),
}));

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }, { slots }: SetupContext) =>
    h('span', slots.default ? slots.default() : props.text),
}));

vi.mock('@/components/ui/ListPagination.vue', () => ({
  default: (props: { current?: number; total?: number; onChangePage?: (page: number) => void }) =>
    h('div', { 'data-pagination': String(props.total ?? 0) }, [
      h(
        'button',
        {
          type: 'button',
          'data-next-page': 'true',
          onClick: () => props.onChangePage?.((props.current ?? 1) + 1),
        },
        'next'
      ),
    ]),
}));

const RouterLinkStub: FunctionalComponent = (_, { slots }) => h('a', slots.default?.());

function makeRepo(overrides: Partial<RepositoryResp> = {}): RepositoryResp {
  return {
    id: 'repo-1',
    name: 'Backend',
    code: 'backend',
    repository_type: 'remote_git',
    repository_url: 'https://example.test/backend.git',
    default_branch: 'master',
    has_credential: false,
    git_credential_id: '',
    git_credential_name: '',
    variables: [],
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    ...overrides,
  };
}

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

function mountPage(activeProjectId: string | null = 'proj-1') {
  const pinia = createPinia();
  setActivePinia(pinia);
  const projectStore = useProjectStore();
  if (activeProjectId) {
    projectStore.setActiveProject(activeProjectId);
  }
  const container = document.createElement('div');
  document.body.appendChild(container);
  const app = createApp(RepositoryPage);
  app.use(pinia);
  app.use(i18n);
  app.component('RouterLink', RouterLinkStub);
  app.mount(container);
  return {
    container,
    projectStore,
    unmount() {
      app.unmount();
      container.remove();
    },
  };
}

describe('RepositoryPage', () => {
  beforeEach(() => {
    localStorage.clear();
    routerPush.mockReset();
    toastSuccess.mockReset();
    toastError.mockReset();
    vi.mocked(repositoryApi.list).mockReset();
    vi.mocked(repositoryApi.create).mockReset();
    vi.mocked(repositoryApi.update).mockReset();
    vi.mocked(repositoryApi.delete).mockReset();
  });

  it('waits silently without error toast when activeProjectId is null and hides pagination on error', async () => {
    const view = mountPage(null);
    await flush();

    expect(repositoryApi.list).not.toHaveBeenCalled();
    expect(toastError).not.toHaveBeenCalled();
    expect(view.container.querySelector('[data-pagination]')).toBeNull();

    vi.mocked(repositoryApi.list).mockRejectedValueOnce(new Error('List failed'));
    view.projectStore.setActiveProject('proj-1');
    await flush();

    expect(view.container.querySelector('[role="alert"]')?.textContent).toContain('List failed');
    expect(view.container.querySelector('[data-pagination]')).toBeNull();
    view.unmount();
  });

  it('keeps uncommitted search text out of pagination requests and deletes without delete_workspace', async () => {
    vi.mocked(repositoryApi.list)
      .mockResolvedValueOnce({
        items: [makeRepo()],
        total: 20,
        page: 1,
        per_page: 10,
        pages: 2,
      })
      .mockResolvedValueOnce({
        items: [makeRepo({ id: 'repo-2', name: 'Worker', code: 'worker' })],
        total: 20,
        page: 2,
        per_page: 10,
        pages: 2,
      })
      .mockResolvedValueOnce({
        items: [],
        total: 0,
        page: 1,
        per_page: 10,
        pages: 0,
      });
    vi.mocked(repositoryApi.delete).mockResolvedValueOnce();

    const view = mountPage('proj-1');
    await flush();

    // Type search text WITHOUT submitting search
    const searchInput = view.container.querySelector('input') as HTMLInputElement;
    searchInput.value = 'unsubmitted';
    searchInput.dispatchEvent(new Event('input'));
    await nextTick();

    // Paginate to page 2 -> must NOT send search='unsubmitted'
    (view.container.querySelector('[data-next-page]') as HTMLButtonElement).click();
    await flush();
    expect(repositoryApi.list).toHaveBeenLastCalledWith('proj-1', {
      page: 2,
      per_page: 10,
      search: undefined,
    });

    // Open delete dialog -> must have NO checkbox (no fake delete_workspace)
    const deleteBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('common.delete'))
    );
    deleteBtn?.click();
    await nextTick();

    const deleteTitle = i18n.global.t('repository.delete');
    const dialog = view.container.querySelector(`[data-dialog="${deleteTitle}"]`);
    expect(dialog).not.toBeNull();
    expect(dialog?.querySelector('input[type="checkbox"]')).toBeNull();

    const confirmBtn = Array.from(dialog?.querySelectorAll('button') ?? []).find((button) =>
      button.textContent?.includes(i18n.global.t('common.confirm'))
    );
    confirmBtn?.click();
    await flush();

    expect(repositoryApi.delete).toHaveBeenCalledWith('proj-1', 'repo-2');
    view.unmount();
  });

  it('defaults create default_branch to master and submits normalized payload', async () => {
    vi.mocked(repositoryApi.list).mockResolvedValueOnce({
      items: [],
      total: 0,
      page: 1,
      per_page: 10,
      pages: 0,
    });
    vi.mocked(repositoryApi.create).mockResolvedValueOnce(makeRepo({ id: 'repo-new' }));

    const view = mountPage('proj-1');
    await flush();

    const createBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('common.create'))
    );
    createBtn?.click();
    await nextTick();

    const nameInput = view.container.querySelector('#create-repository-name') as HTMLInputElement;
    const codeInput = view.container.querySelector('#create-repository-code') as HTMLInputElement;
    const urlInput = view.container.querySelector('#create-repository-url') as HTMLInputElement;
    const branchInput = view.container.querySelector(
      '#create-repository-default-branch'
    ) as HTMLInputElement;
    expect(branchInput.value).toBe('master');

    nameInput.value = 'API';
    nameInput.dispatchEvent(new Event('input'));
    codeInput.value = 'api';
    codeInput.dispatchEvent(new Event('input'));
    urlInput.value = 'https://example.test/api.git';
    urlInput.dispatchEvent(new Event('input'));
    branchInput.value = '   ';
    branchInput.dispatchEvent(new Event('input'));
    await nextTick();

    const form = view.container.querySelector('form') as HTMLFormElement;
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await flush();

    expect(repositoryApi.create).toHaveBeenCalledWith('proj-1', {
      name: 'API',
      code: 'api',
      repository_type: 'remote_git',
      repository_url: 'https://example.test/api.git',
      git_credential_id: undefined,
      variable_overrides: [],
      default_branch: 'master',
    });
    expect(routerPush).toHaveBeenCalledWith('/p/proj-1/repository/repo-new');
    view.unmount();
  });
});
