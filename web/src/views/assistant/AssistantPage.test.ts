// @vitest-environment happy-dom
import { createPinia, setActivePinia } from 'pinia';
import { createApp, h, nextTick, reactive, type SetupContext } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { assistantApi } from '@/api/assistant/assistant';
import { PERMISSIONS } from '@/constants/permissions';
import i18n from '@/i18n';
import { useAuthStore } from '@/stores/auth';
import { useProjectStore } from '@/stores/project';
import AssistantPage from './AssistantPage.vue';

const { routerReplace, routeState, toastError, toastInfo, toastSuccess } = vi.hoisted(() => ({
  routerReplace: vi.fn(),
  routeState: {
    name: 'Assistant',
    query: {} as Record<string, string | undefined>,
  },
  toastError: vi.fn(),
  toastInfo: vi.fn(),
  toastSuccess: vi.fn(),
}));

const reactiveRoute = reactive(routeState);

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return {
    ...actual,
    useRoute: () => reactiveRoute,
    useRouter: () => ({
      replace: routerReplace,
    }),
  };
});

vi.mock('@/utils/request', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/utils/request')>();
  class MockApiError extends Error {
    status?: number;
    code?: string;
    requestId?: string;
    kind?: string;
    constructor(
      message: string,
      status?: number,
      code?: string,
      requestId?: string,
      kind?: string
    ) {
      super(message);
      this.status = status;
      this.code = code;
      this.requestId = requestId;
      this.kind = kind;
    }
  }
  return {
    ...actual,
    ApiError: MockApiError,
    default: { get: vi.fn(), post: vi.fn(), delete: vi.fn() },
  };
});

vi.mock('@/api/assistant/assistant', () => ({
  assistantApi: {
    listConversations: vi.fn(),
    getConversation: vi.fn(),
    deleteConversation: vi.fn(),
    completeTurnStream: vi.fn(),
  },
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    error: toastError,
    info: toastInfo,
    success: toastSuccess,
  }),
}));

vi.mock('@/components/ui/AppDrawer.vue', () => ({
  default: (props: { open?: boolean }, { slots }: SetupContext) =>
    props.open ? h('div', { 'data-drawer': 'true' }, [slots.actions?.(), slots.default?.()]) : null,
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: SetupContext) =>
    props.open ? h('div', { 'data-dialog': 'true' }, [slots.default?.(), slots.footer?.()]) : null,
}));

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: () => h('div', { 'data-select': 'true' }),
}));

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }, { slots }: SetupContext) =>
    h('span', slots.default ? slots.default() : props.text),
}));

vi.mock('@/components/ui/MarkdownContent.vue', () => ({
  default: (props: { content?: string }) => h('div', props.content),
}));

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

describe('AssistantPage', () => {
  beforeEach(() => {
    localStorage.clear();
    reactiveRoute.name = 'Assistant';
    reactiveRoute.query = {};
    routerReplace.mockReset();
    toastError.mockReset();
    toastInfo.mockReset();
    toastSuccess.mockReset();
    vi.mocked(assistantApi.listConversations).mockReset();
    vi.mocked(assistantApi.getConversation).mockReset();
  });

  it('does not block history auto-selection on prompt deep-link for read-only users and sets aria-expanded on history toggle', async () => {
    reactiveRoute.query = { prompt: 'Investigate deploy', readonly: '1' };
    vi.mocked(assistantApi.listConversations).mockResolvedValueOnce({
      items: [
        {
          id: 'conv-1',
          project_id: 'proj-1',
          title: 'Saved History',
          created_at: '2026-01-01T00:00:00Z',
          updated_at: '2026-01-01T00:00:00Z',
        },
      ],
    });
    vi.mocked(assistantApi.getConversation).mockResolvedValueOnce({
      conversation: {
        id: 'conv-1',
        project_id: 'proj-1',
        title: 'Saved History',
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
      },
      messages: [{ role: 'assistant', content: 'Historic answer', tool_calls: [], created_at: '' }],
    });

    const pinia = createPinia();
    setActivePinia(pinia);
    const authStore = useAuthStore();
    authStore.user = {
      id: 'u1',
      username: 'viewer',
      email: 'viewer@example.com',
      permissions: [PERMISSIONS.DIALOGUE_READ],
    } as never;
    const projectStore = useProjectStore();
    projectStore.setActiveProject('proj-1');

    const container = document.createElement('div');
    document.body.appendChild(container);
    const app = createApp(AssistantPage);
    app.use(pinia);
    app.use(i18n);
    app.mount(container);
    await flush();

    // History was auto-selected despite ?prompt=... because user is read-only
    expect(assistantApi.getConversation).toHaveBeenCalledWith(
      'proj-1',
      'conv-1',
      expect.any(AbortSignal)
    );
    expect(container.textContent).toContain('Historic answer');
    expect(container.querySelector('form')).toBeNull();

    const toggleBtn = container.querySelector(
      `[aria-label="${i18n.global.t('assistant.toggleHistory')}"]`
    ) as HTMLButtonElement;
    expect(toggleBtn.getAttribute('aria-expanded')).toBe('true');
    toggleBtn.click();
    await nextTick();
    expect(toggleBtn.getAttribute('aria-expanded')).toBe('false');

    app.unmount();
    container.remove();
  });
});
