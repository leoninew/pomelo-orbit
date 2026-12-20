// @vitest-environment happy-dom
import { createPinia, setActivePinia } from 'pinia';
import { createApp, h, nextTick, reactive, type FunctionalComponent, type SetupContext } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { projectApi } from '@/api/project/project';
import type { ProjectResp } from '@/gen/proto/orbit/v1/project/project';
import i18n from '@/i18n';
import { useProjectInitializationStore } from '@/stores/projectInitialization';
import ProjectPage from './ProjectPage.vue';

const { routerPush, routerReplace, routeState, toastSuccess, toastError } = vi.hoisted(() => ({
  routerPush: vi.fn(),
  routerReplace: vi.fn(),
  routeState: {
    query: {} as Record<string, string | undefined>,
  },
  toastSuccess: vi.fn(),
  toastError: vi.fn(),
}));

const reactiveRoute = reactive(routeState);

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return {
    ...actual,
    useRoute: () => reactiveRoute,
    useRouter: () => ({
      push: routerPush,
      replace: routerReplace,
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

vi.mock('reka-ui', () => ({
  ToolbarRoot: (_: unknown, { slots }: SetupContext) =>
    h('div', { 'data-toolbar': 'true' }, slots.default?.()),
  SwitchRoot: (
    props: {
      modelValue?: boolean;
      'model-value'?: boolean;
      disabled?: boolean;
      'onUpdate:modelValue'?: (value: boolean) => void;
    },
    { slots }: SetupContext
  ) =>
    h(
      'button',
      {
        type: 'button',
        'data-switch': 'true',
        disabled: props.disabled,
        onClick: () =>
          props['onUpdate:modelValue']?.(!(props.modelValue ?? props['model-value'] ?? false)),
      },
      slots.default?.()
    ),
  SwitchThumb: () => h('span'),
}));

vi.mock('@/api/project/project', () => ({
  projectApi: {
    list: vi.fn(),
    create: vi.fn(),
    update: vi.fn(),
    deprecate: vi.fn(),
    restore: vi.fn(),
    delete: vi.fn(),
    importHandover: vi.fn(),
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
    props: {
      open?: boolean;
      title?: string;
      'onUpdate:open'?: (open: boolean) => void;
    },
    { slots }: SetupContext
  ) =>
    props.open
      ? h('div', { 'data-dialog': props.title }, [
          h(
            'button',
            {
              type: 'button',
              'data-dialog-close': props.title,
              onClick: () => props['onUpdate:open']?.(false),
            },
            'x'
          ),
          slots.default?.(),
          slots.footer?.(),
        ])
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

vi.mock('@/components/ui/ComboboxSelect.vue', () => ({
  default: () => h('div', { 'data-combobox': 'true' }),
}));

vi.mock('@/components/ui/AppTableTime.vue', () => ({
  default: (props: { time?: string }) => h('span', props.time ?? ''),
}));

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }, { slots }: SetupContext) =>
    h('span', slots.default ? slots.default() : props.text),
}));

vi.mock('@/components/ui/ListPagination.vue', () => ({
  default: (props: { total?: number }) => h('div', { 'data-pagination': String(props.total ?? 0) }),
}));

const RouterLinkStub: FunctionalComponent = (_, { slots }) => h('a', slots.default?.());

function makeProject(overrides: Partial<ProjectResp> = {}): ProjectResp {
  return {
    id: 'p1',
    name: 'Alpha Project',
    code: 'alpha',
    is_active: true,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    ...overrides,
  };
}

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

function mountPage() {
  const pinia = createPinia();
  setActivePinia(pinia);
  const container = document.createElement('div');
  document.body.appendChild(container);
  const app = createApp(ProjectPage);
  app.use(pinia);
  app.use(i18n);
  app.component('RouterLink', RouterLinkStub);
  app.mount(container);
  return {
    container,
    unmount() {
      app.unmount();
      container.remove();
    },
  };
}

describe('ProjectPage', () => {
  beforeEach(() => {
    localStorage.clear();
    reactiveRoute.query = {};
    routerPush.mockReset();
    routerReplace.mockReset();
    toastSuccess.mockReset();
    toastError.mockReset();
    vi.mocked(projectApi.list).mockReset();
    vi.mocked(projectApi.create).mockReset();
    vi.mocked(projectApi.delete).mockReset();
  });

  it('shows retryable error state without pagination and still handles ?handover=import query', async () => {
    reactiveRoute.query = { handover: 'import' };
    vi.mocked(projectApi.list).mockRejectedValueOnce(new Error('Network down'));

    const view = mountPage();
    await flush();

    expect(view.container.querySelector('[role="alert"]')?.textContent).toContain('Network down');
    expect(view.container.querySelector('[data-pagination]')).toBeNull();

    const handoverTitle = i18n.global.t('project.importHandover');
    expect(view.container.querySelector(`[data-dialog="${handoverTitle}"]`)).not.toBeNull();

    const closeBtn = view.container.querySelector(
      `[data-dialog-close="${handoverTitle}"]`
    ) as HTMLButtonElement;
    closeBtn.click();
    await nextTick();
    expect(routerReplace).toHaveBeenCalledWith({ query: {} });

    vi.mocked(projectApi.list).mockResolvedValueOnce({ items: [makeProject()] });
    const retryBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('common.retry'))
    );
    retryBtn?.click();
    await flush();

    expect(view.container.textContent).toContain('Alpha Project');
    expect(view.container.querySelector('[data-pagination="1"]')).not.toBeNull();
    view.unmount();
  });

  it('creates project with trimmed code and navigates with returnTo=/p/p-new/gateway', async () => {
    const created = makeProject({ id: 'p-new', name: 'New App', code: 'new-app' });
    vi.mocked(projectApi.list)
      .mockResolvedValueOnce({ items: [] })
      .mockResolvedValueOnce({ items: [created] });
    vi.mocked(projectApi.create).mockResolvedValueOnce(created);

    const view = mountPage();
    await flush();

    const createBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('project.createProject'))
    );
    createBtn?.click();
    await nextTick();

    const nameInput = view.container.querySelector('#project-name') as HTMLInputElement;
    const codeInput = view.container.querySelector('#project-code') as HTMLInputElement;
    nameInput.value = '  New App  ';
    nameInput.dispatchEvent(new Event('input'));
    codeInput.value = '  new-app  ';
    codeInput.dispatchEvent(new Event('input'));
    await nextTick();

    const form = view.container.querySelector('form') as HTMLFormElement;
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await flush();

    expect(projectApi.create).toHaveBeenCalledWith({ name: 'New App', code: 'new-app' });
    expect(routerPush).toHaveBeenCalledWith({
      name: 'ProjectInitialization',
      params: { id: 'p-new' },
      query: { returnTo: '/p/p-new/gateway' },
    });
    view.unmount();
  });

  it('rejects non-JSON handover file, filters client-side without refetch, and clears init cache on delete', async () => {
    const deprecated = makeProject({ id: 'p-dep', name: 'Old', code: 'old', is_active: false });
    localStorage.setItem('pomelo_orbit_project_status_filter', JSON.stringify('deprecated'));
    vi.mocked(projectApi.list).mockResolvedValue({ items: [deprecated] });
    vi.mocked(projectApi.delete).mockResolvedValueOnce();

    const view = mountPage();
    await flush();

    const initStore = useProjectInitializationStore();
    const clearSpy = vi.spyOn(initStore, 'clear');

    const searchInput = view.container.querySelector('input') as HTMLInputElement;
    searchInput.value = 'old';
    searchInput.dispatchEvent(new Event('input'));
    searchInput.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
    await flush();
    expect(projectApi.list).toHaveBeenCalledTimes(1);

    const importBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('project.importHandover'))
    );
    importBtn?.click();
    await nextTick();

    const fileInput = view.container.querySelector('#handover-file') as HTMLInputElement;
    const badFile = new File(['hello'], 'notes.txt', { type: 'text/plain' });
    Object.defineProperty(fileInput, 'files', { value: [badFile], configurable: true });
    fileInput.dispatchEvent(new Event('change'));
    await nextTick();

    expect(view.container.querySelector('#handover-file-error')?.textContent).toContain(
      i18n.global.t('project.handoverFileInvalid')
    );

    const deleteBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('common.delete'))
    );
    deleteBtn?.click();
    await nextTick();

    const deleteTitle = i18n.global.t('project.deleteProject');
    const deleteDialog = view.container.querySelector(`[data-dialog="${deleteTitle}"]`);
    const confirmBtn = Array.from(deleteDialog?.querySelectorAll('button') ?? []).find((button) =>
      button.textContent?.includes(i18n.global.t('common.confirm'))
    );
    confirmBtn?.click();
    await flush();

    expect(projectApi.delete).toHaveBeenCalledWith('p-dep');
    expect(clearSpy).toHaveBeenCalledWith('p-dep');
    view.unmount();
  });
});
