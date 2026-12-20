// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type {
  ApplicationPaginatedResp,
  ApplicationResp,
} from '@/gen/proto/orbit/v1/application/application';
import i18n from '@/i18n';

const { listMock, createMock, routerPushMock, toastErrorMock, projectStoreRef } = vi.hoisted(
  () => ({
    listMock: vi.fn(),
    createMock: vi.fn(),
    routerPushMock: vi.fn(),
    toastErrorMock: vi.fn(),
    projectStoreRef: {
      current: { activeProjectId: 'proj-a' as string | null },
    },
  })
);

vi.mock('vue-router', () => ({
  useRouter: () => ({
    push: routerPushMock,
  }),
}));

vi.mock('@/api/application/application', () => ({
  applicationApi: {
    list: listMock,
    create: createMock,
    delete: vi.fn(),
  },
}));

vi.mock('@/stores/project', () => ({
  useProjectStore: () => projectStoreRef.current,
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: vi.fn(),
    error: toastErrorMock,
  }),
}));

vi.mock('reka-ui', () => ({
  ToolbarRoot: (_props: Record<string, unknown>, { slots }: { slots: Slots }) =>
    h('div', { role: 'toolbar' }, slots.default?.()),
}));

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }, { slots }: { slots: Slots }) =>
    h('span', slots.default ? slots.default() : props.text),
}));

vi.mock('@/components/ui/ListPagination.vue', () => ({
  default: () => h('div', { 'data-test': 'pagination' }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: { slots: Slots }) =>
    props.open ? h('div', { class: 'mock-dialog' }, [slots.default?.(), slots.footer?.()]) : null,
}));

vi.mock('@/views/application/components/ApplicationEditDialog.vue', () => ({
  default: () => null,
}));

import ApplicationPage from './ApplicationPage.vue';

const reactiveProjectStore = reactive<{ activeProjectId: string | null }>({
  activeProjectId: 'proj-a',
});
projectStoreRef.current = reactiveProjectStore;

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleApplication(overrides: Partial<ApplicationResp> = {}): ApplicationResp {
  return {
    id: 'app-a',
    project_id: 'proj-a',
    name: 'Alpha App',
    code: 'alpha',
    kind: 'standard',
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    ...overrides,
  };
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

async function flushPromises() {
  await Promise.resolve();
  await Promise.resolve();
  await nextTick();
}

function mountPage() {
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () => h(ApplicationPage),
  }).use(i18n);
  app.component('RouterLink', (props: { to?: string }, { slots }: { slots: Slots }) =>
    h('a', { href: props.to }, slots.default?.())
  );
  app.mount(target);
  return target;
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  reactiveProjectStore.activeProjectId = 'proj-a';
  vi.clearAllMocks();
});

describe('ApplicationPage', () => {
  it('reloads on project switch and discards stale responses and rejections', async () => {
    const reqA = deferred<ApplicationPaginatedResp>();
    const reqB = deferred<ApplicationPaginatedResp>();
    listMock.mockImplementation((projectId: string) =>
      projectId === 'proj-a' ? reqA.promise : reqB.promise
    );

    const root = mountPage();
    await nextTick();
    expect(listMock).toHaveBeenCalledWith('proj-a', expect.any(Object));

    reactiveProjectStore.activeProjectId = 'proj-b';
    await nextTick();
    expect(listMock).toHaveBeenCalledWith('proj-b', expect.any(Object));

    reqB.resolve({
      items: [sampleApplication({ id: 'app-b', name: 'Beta App', kind: 'gateway' })],
      total: 1,
      page: 1,
      per_page: 10,
      pages: 1,
    });
    await flushPromises();
    expect(root.textContent).toContain('Beta App');

    reqA.reject(new Error('stale failure'));
    await flushPromises();

    expect(root.textContent).toContain('Beta App');
    expect(toastErrorMock).not.toHaveBeenCalled();
  });

  it('trims application name on create and navigates to created application detail', async () => {
    listMock.mockResolvedValue({
      items: [sampleApplication()],
      total: 1,
      page: 1,
      per_page: 10,
      pages: 1,
    });
    createMock.mockResolvedValue(sampleApplication({ id: 'app-new', name: 'New App' }));

    const root = mountPage();
    await flushPromises();

    const createTrigger = Array.from(root.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('application.createApplication')
    );
    createTrigger?.click();
    await nextTick();

    const inputs = root.querySelectorAll<HTMLInputElement>('.mock-dialog input');
    const nameInput = inputs[0];
    const codeInput = inputs[1];
    if (!nameInput || !codeInput) {
      throw new Error('Create form inputs not found');
    }
    nameInput.value = '  New App  ';
    nameInput.dispatchEvent(new Event('input', { bubbles: true }));
    codeInput.value = 'new-app';
    codeInput.dispatchEvent(new Event('input', { bubbles: true }));
    await nextTick();

    const submitButton = Array.from(
      root.querySelectorAll<HTMLButtonElement>('.mock-dialog button')
    ).find((btn) => btn.textContent?.trim() === i18n.global.t('common.create'));
    submitButton?.click();
    await flushPromises();

    expect(createMock).toHaveBeenCalledWith('proj-a', {
      name: 'New App',
      code: 'new-app',
      kind: 'standard',
    });
    expect(routerPushMock).toHaveBeenCalledWith('/p/proj-a/application/app-new');
  });
});
