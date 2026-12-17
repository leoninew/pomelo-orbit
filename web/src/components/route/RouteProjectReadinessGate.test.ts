// @vitest-environment happy-dom
import { createApp, h, nextTick, ref, type Ref, type Slots } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { projectInitializationApi } from '@/api/project/initialization';
import messages from '@/i18n/locales/zh-CN';
import RouteProjectReadinessGate from './RouteProjectReadinessGate.vue';

vi.mock('@/api/project/initialization', () => ({
  projectInitializationApi: {
    getStatus: vi.fn(),
  },
}));

const mockedGetStatus = vi.mocked(projectInitializationApi.getStatus);

function flushPromises() {
  return new Promise((resolve) => setTimeout(resolve, 0));
}

function mountGate(projectId: Ref<string | null>, returnTo: string, onReady: (id: string) => void) {
  const target = document.createElement('div');
  const app = createApp({
    render: () =>
      h(
        RouteProjectReadinessGate,
        {
          projectId: projectId.value,
          returnTo,
          onReady,
        },
        { default: () => h('div', { 'data-testid': 'ready-content' }, 'Ready Content') }
      ),
  });
  app.component(
    'RouterLink',
    (
      props: { to: { name: string; params: { id: string }; query: { returnTo: string } } },
      { slots }: { slots: Slots }
    ) =>
      h(
        'a',
        {
          'data-route-name': props.to.name,
          'data-project-id': props.to.params.id,
          'data-return-to': props.to.query.returnTo,
        },
        slots.default?.()
      )
  );
  app.use(createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': messages } }));
  document.body.append(target);
  app.mount(target);
  return {
    target,
    cleanup() {
      app.unmount();
      target.remove();
    },
  };
}

describe('RouteProjectReadinessGate', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('shows initialization link with returnTo when project is not ready, then renders slot and emits ready', async () => {
    mockedGetStatus.mockResolvedValueOnce({ status: 'needs_gateway' } as never);
    mockedGetStatus.mockResolvedValueOnce({ status: 'ready' } as never);

    const projectId = ref<string | null>('proj-1');
    const onReady = vi.fn();
    const { target, cleanup } = mountGate(projectId, '/route/traefik', onReady);

    try {
      await flushPromises();
      await nextTick();
      const link = target.querySelector('a');
      expect(link?.getAttribute('data-route-name')).toBe('ProjectInitialization');
      expect(link?.getAttribute('data-project-id')).toBe('proj-1');
      expect(link?.getAttribute('data-return-to')).toBe('/route/traefik');
      expect(target.querySelector('[data-testid="ready-content"]')).toBeNull();
      expect(onReady).not.toHaveBeenCalled();

      projectId.value = 'proj-2';
      await flushPromises();
      await nextTick();
      expect(target.querySelector('[data-testid="ready-content"]')?.textContent).toBe(
        'Ready Content'
      );
      expect(onReady).toHaveBeenCalledWith('proj-2');
    } finally {
      cleanup();
    }
  });

  it('ignores stale readiness responses after switching projects and renders load error on failure', async () => {
    let resolveFirst!: (value: { status: string }) => void;
    mockedGetStatus.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveFirst = resolve;
        }) as never
    );
    mockedGetStatus.mockRejectedValueOnce(new Error('network error'));

    const projectId = ref<string | null>('proj-1');
    const onReady = vi.fn();
    const { target, cleanup } = mountGate(projectId, '/routes', onReady);

    try {
      projectId.value = 'proj-2';
      await flushPromises();
      await nextTick();

      resolveFirst({ status: 'ready' });
      await flushPromises();
      await nextTick();

      expect(onReady).not.toHaveBeenCalled();
      expect(target.querySelector('[data-testid="ready-content"]')).toBeNull();
      expect(target.textContent).toContain(messages.route.toast.loadFailed);
    } finally {
      cleanup();
    }
  });
});
