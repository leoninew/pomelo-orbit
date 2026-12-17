// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n, { setLocale } from '@/i18n';
import AppTopBar from './AppTopBar.vue';

const {
  mockRouterPush,
  mockRouterReplace,
  mockRouterGo,
  mockCurrentRoute,
  mockFetchProjects,
  mockSetActiveProject,
  mockToastError,
  mockProjectState,
} = vi.hoisted(() => ({
  mockRouterPush: vi.fn(),
  mockRouterReplace: vi.fn(),
  mockRouterGo: vi.fn(),
  mockCurrentRoute: {
    value: {
      path: '/repository/repo-1',
      params: { id: 'repo-1' },
      meta: { menuKey: 'repository' },
    },
  },
  mockFetchProjects: vi.fn(),
  mockSetActiveProject: vi.fn(),
  mockToastError: vi.fn(),
  mockProjectState: {
    loading: false,
    projects: [] as Array<{ id: string; name: string; code: string; is_active: boolean }>,
    activeProjectId: 'proj-1' as string | null,
    activeProjectName: 'Project One' as string | null,
  },
}));

vi.mock('/logo-128.png', () => ({ default: '/logo-128.png' }));

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return {
    ...actual,
    useRouter: () => ({
      push: mockRouterPush,
      replace: mockRouterReplace,
      go: mockRouterGo,
      currentRoute: mockCurrentRoute,
    }),
  };
});

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    hasPermission: () => true,
  }),
}));

vi.mock('@/stores/project', () => ({
  useProjectStore: () => ({
    get loading() {
      return mockProjectState.loading;
    },
    get projects() {
      return mockProjectState.projects;
    },
    get activeProjects() {
      return mockProjectState.projects.filter((project) => project.is_active);
    },
    get activeProjectId() {
      return mockProjectState.activeProjectId;
    },
    get activeProjectName() {
      return mockProjectState.activeProjectName;
    },
    fetchProjects: mockFetchProjects,
    setActiveProject: mockSetActiveProject,
  }),
}));

vi.mock('@/composables/useTheme', () => ({
  useTheme: () => ({
    theme: { value: 'light' },
    cycleTheme: vi.fn(),
  }),
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    error: mockToastError,
  }),
}));

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('span', slots.default?.()),
}));

vi.mock('reka-ui', () => ({
  NavigationMenuRoot: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('nav', attrs, slots.default?.()),
  NavigationMenuList: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('ul', slots.default?.()),
  NavigationMenuItem: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('li', slots.default?.()),
  NavigationMenuLink: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('div', slots.default?.()),
  ToolbarRoot: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('div', { role: 'toolbar', ...attrs }, slots.default?.()),
  ToolbarButton: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('button', { type: 'button', ...attrs }, slots.default?.()),
  DropdownMenuRoot: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) => {
    const onUpdateOpen = attrs['onUpdate:open'] as ((open: boolean) => void) | undefined;
    return h('div', { 'data-testid': 'project-dropdown' }, [
      h(
        'button',
        {
          type: 'button',
          'data-testid': 'open-project-menu',
          onClick: () => onUpdateOpen?.(true),
        },
        'open'
      ),
      slots.default?.(),
    ]);
  },
  DropdownMenuTrigger: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) =>
    h('button', { type: 'button', ...attrs }, slots.default?.()),
  DropdownMenuPortal: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('div', slots.default?.()),
  DropdownMenuContent: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('div', { 'data-testid': 'project-menu-content' }, slots.default?.()),
  DropdownMenuItem: (props: Record<string, unknown>, { attrs, slots }: SetupContext) => {
    const onSelect = attrs.onSelect as (() => void) | undefined;
    return h(
      'button',
      {
        type: 'button',
        'data-testid': 'project-option',
        disabled: Boolean(props.disabled ?? attrs.disabled),
        onClick: () => {
          if (!props.disabled && !attrs.disabled) {
            onSelect?.();
          }
        },
      },
      slots.default?.()
    );
  },
}));

async function flush() {
  await Promise.resolve();
  await nextTick();
  await Promise.resolve();
  await nextTick();
}

describe('AppTopBar', () => {
  const containers: HTMLElement[] = [];

  function mountTopBar() {
    const container = document.createElement('div');
    document.body.appendChild(container);
    containers.push(container);
    const state = reactive({ currentModule: 'pipeline' as const });
    const app = createApp(() => h(AppTopBar, { currentModule: state.currentModule }));
    app.component(
      'RouterLink',
      (props: Record<string, unknown>, { attrs, slots }: Pick<SetupContext, 'attrs' | 'slots'>) =>
        h('a', { href: String(props.to ?? attrs.to ?? '#'), ...attrs }, slots.default?.())
    );
    app.use(i18n);
    app.mount(container);
    return { container, unmount: () => app.unmount() };
  }

  beforeEach(() => {
    vi.clearAllMocks();
    setLocale('zh-CN');
    mockProjectState.loading = false;
    mockProjectState.projects = [];
    mockProjectState.activeProjectId = 'proj-1';
    mockProjectState.activeProjectName = 'Project One';
    mockCurrentRoute.value = {
      path: '/repository/repo-1',
      params: { id: 'repo-1' },
      meta: { menuKey: 'repository' },
    };
    mockFetchProjects.mockResolvedValue([]);
    mockRouterReplace.mockResolvedValue(undefined);
    mockRouterPush.mockResolvedValue(undefined);
  });

  afterEach(() => {
    for (const container of containers.splice(0)) {
      container.remove();
    }
  });

  it('lazily loads projects on @update:open and renders inline retry error when loading fails', async () => {
    mockFetchProjects.mockRejectedValueOnce(new Error('load failed'));
    const { container, unmount } = mountTopBar();

    (container.querySelector('[data-testid="open-project-menu"]') as HTMLButtonElement).click();
    await flush();

    expect(mockFetchProjects).toHaveBeenCalledTimes(1);
    expect(mockFetchProjects.mock.calls[0]?.[0]).toBeInstanceOf(AbortSignal);
    const alert = container.querySelector('[role="alert"]');
    expect(alert?.textContent).toContain('load failed');

    mockFetchProjects.mockImplementationOnce(async () => {
      mockProjectState.projects = [
        { id: 'proj-1', name: 'Project One', code: 'p1', is_active: true },
        { id: 'proj-2', name: 'Project Two', code: 'p2', is_active: true },
      ];
      return mockProjectState.projects;
    });

    const retryBtn = alert?.querySelector('button') as HTMLButtonElement;
    retryBtn.click();
    await flush();

    expect(mockFetchProjects).toHaveBeenCalledTimes(2);
    expect(container.querySelector('[role="alert"]')).toBeNull();
    unmount();
  });

  it('leaves detail route before reloading on project switch and skips reload on initialization route', async () => {
    mockProjectState.projects = [
      { id: 'proj-1', name: 'Project One', code: 'p1', is_active: true },
      { id: 'proj-2', name: 'Project Two', code: 'p2', is_active: true },
    ];
    let resolveReplace!: () => void;
    mockRouterReplace.mockReturnValueOnce(
      new Promise<void>((resolve) => {
        resolveReplace = resolve;
      })
    );

    const { container, unmount } = mountTopBar();
    const options = container.querySelectorAll('[data-testid="project-option"]');
    const secondOption = options[1] as HTMLButtonElement;

    secondOption.click();
    secondOption.click();
    await flush();
    expect(mockRouterReplace).toHaveBeenCalledTimes(1);
    expect(mockRouterReplace).toHaveBeenCalledWith('/repository');

    resolveReplace();
    await flush();
    expect(mockSetActiveProject).toHaveBeenCalledWith('proj-2');
    expect(mockRouterGo).toHaveBeenCalledWith(0);

    // Initialization route navigates directly without router.go(0)
    mockRouterGo.mockClear();
    mockSetActiveProject.mockClear();
    mockCurrentRoute.value = {
      path: '/project/proj-1/initialization',
      params: { id: 'proj-1' },
      meta: { menuKey: 'projects' },
    };
    secondOption.click();
    await flush();

    expect(mockSetActiveProject).toHaveBeenCalledWith('proj-2');
    expect(mockRouterPush).toHaveBeenCalledWith({
      name: 'ProjectInitialization',
      params: { id: 'proj-2' },
    });
    expect(mockRouterGo).not.toHaveBeenCalled();

    unmount();
  });
});
