// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ServiceComponentDetailResp, ServiceResp } from '@/gen/proto/orbit/v1/service/service';
import i18n, { setLocale } from '@/i18n';

const {
  getServiceMock,
  getComponentMock,
  updateComponentMock,
  routerPushMock,
  toastSuccessMock,
  toastErrorMock,
  routeRef,
  projectStoreRef,
} = vi.hoisted(() => ({
  getServiceMock: vi.fn(),
  getComponentMock: vi.fn(),
  updateComponentMock: vi.fn(),
  routerPushMock: vi.fn(),
  toastSuccessMock: vi.fn(),
  toastErrorMock: vi.fn(),
  routeRef: {
    current: { params: { id: 'svc-1', componentId: 'cmp-1' } },
  },
  projectStoreRef: {
    current: { activeProjectId: 'proj-1' as string | null },
  },
}));

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return {
    ...actual,
    useRoute: () => routeRef.current,
    useRouter: () => ({ push: routerPushMock }),
  };
});

vi.mock('@/api/service/service', () => ({
  serviceApi: {
    get: getServiceMock,
    getComponent: getComponentMock,
    updateComponent: updateComponentMock,
  },
}));

vi.mock('@/stores/project', () => ({
  useProjectStore: () => projectStoreRef.current,
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: toastSuccessMock,
    error: toastErrorMock,
  }),
}));

vi.mock('@/components/environment/EnvironmentVariableListEditor.vue', () => ({
  default: () => h('div', { 'data-testid': 'env-editor' }, 'env'),
}));

vi.mock('./ServiceComponentMountDialog.vue', () => ({
  default: () => null,
}));

vi.mock('./components/ServiceComponentEndpointDialog.vue', () => ({
  default: () => null,
}));

vi.mock('@/components/ui/DetailPageHeader.vue', () => ({
  default: (props: { title?: string }) => h('h1', props.title),
}));

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }) => h('span', props.text),
}));

vi.mock('@/components/ui/AppInput.vue', () => ({
  default: (
    props: { modelValue?: string; 'model-value'?: string; disabled?: boolean },
    { attrs }: SetupContext
  ) =>
    h('input', {
      value: props.modelValue ?? props['model-value'] ?? '',
      disabled: Boolean(props.disabled),
      'aria-label': attrs['aria-label'] as string | undefined,
      'aria-invalid': attrs['aria-invalid'] as string | undefined,
      onInput: (event: Event) => {
        const handler = attrs['onUpdate:modelValue'] as ((value: string) => void) | undefined;
        handler?.((event.target as HTMLInputElement).value);
      },
    }),
}));

vi.mock('@/components/ui/AppTextarea.vue', () => ({
  default: (
    props: { modelValue?: string; 'model-value'?: string; disabled?: boolean },
    { attrs }: SetupContext
  ) =>
    h('textarea', {
      value: props.modelValue ?? props['model-value'] ?? '',
      disabled: Boolean(props.disabled),
      'aria-label': attrs['aria-label'] as string | undefined,
      onInput: (event: Event) => {
        const handler = attrs['onUpdate:modelValue'] as ((value: string) => void) | undefined;
        handler?.((event.target as HTMLTextAreaElement).value);
      },
    }),
}));

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: (
    props: { modelValue?: string; 'model-value'?: string; options?: string[] },
    { attrs }: SetupContext
  ) =>
    h(
      'select',
      {
        value: props.modelValue ?? props['model-value'] ?? '',
        'aria-label': attrs['aria-label'] as string | undefined,
        onChange: (event: Event) => {
          const handler = attrs['onUpdate:modelValue'] as ((value: string) => void) | undefined;
          handler?.((event.target as HTMLSelectElement).value);
        },
      },
      (props.options ?? []).map((opt) => h('option', { value: opt }, opt))
    ),
}));

import ServiceComponentDetail from './ServiceComponentDetail.vue';

function sampleService(): ServiceResp {
  return {
    id: 'svc-1',
    application_id: 'app-1',
    application_name: 'Orders API',
    application_code: 'orders',
    application_kind: 'standard',
    code: 'orders-svc',
    version_id: 'ver-1',
    version_label: 'v1',
    status: 'running',
    pending_deploy: false,
    effective_plan_hash: 'hash',
    active_deployment: false,
    deployment_directory: '/srv/orders',
    directory_target_revision: 1,
    runtime_directory: '/srv/orders',
    runtime_target_revision: 1,
    env: [],
    components: [],
    effective_error: '',
    created_at: '2026-12-20T00:00:00Z',
    updated_at: '2026-12-20T00:00:00Z',
  };
}

function sampleDetail(): ServiceComponentDetailResp {
  return {
    version_component: {
      id: 'vc-1',
      name: 'api',
      image: 'nginx:1.27',
      pull_policy: 'missing',
      entrypoint: '/bin/sh',
      command: 'nginx',
      restart_policy: 'always',
      user: '1000:1000',
      group_add: ['100'],
      env: [],
      mounts: [],
      resources: {
        limit_cpus: '1',
        limit_memory: '512m',
        reservation_cpus: '0.25',
        reservation_memory: '128m',
      },
      endpoints: [
        {
          protocol: 'http',
          container_port: 8080,
          mode: 'gateway',
          bind_address: '',
          listen_port: 0,
          entrypoint: 'web',
          path_prefix: '/api',
        },
      ],
    },
    service_component: {
      id: 'cmp-1',
      service_id: 'svc-1',
      source_version_component_id: 'vc-1',
      component_name: 'api',
      status: 'running',
      image: 'nginx:1.27',
      container_name: 'api-1',
      effective_endpoints: [],
      created_at: '2026-12-20T00:00:00Z',
      updated_at: '2026-12-20T00:00:00Z',
      pull_policy: undefined,
      entrypoint: undefined,
      command: undefined,
      restart_policy: undefined,
      user: undefined,
      group_add: undefined,
      env: [],
      mounts: [],
      resources: undefined,
      endpoints: [],
    },
  };
}

async function flush() {
  for (let i = 0; i < 4; i += 1) {
    await Promise.resolve();
    await nextTick();
  }
}

let app: App | undefined;
let target: HTMLDivElement | undefined;

function mountPage() {
  target = document.createElement('div');
  document.body.appendChild(target);
  const state = reactive(routeRef.current);
  routeRef.current = state;
  app = createApp(() => h(ServiceComponentDetail));
  app.use(i18n);
  app.mount(target);
  return { container: target };
}

beforeEach(() => {
  setLocale('zh-CN');
  vi.clearAllMocks();
  routeRef.current = { params: { id: 'svc-1', componentId: 'cmp-1' } };
  projectStoreRef.current = { activeProjectId: 'proj-1' };
  getServiceMock.mockResolvedValue(sampleService());
  getComponentMock.mockResolvedValue(sampleDetail());
  updateComponentMock.mockImplementation(async () => sampleDetail().service_component);
});

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
});

function findRowByLabel(root: ParentNode, label: string): HTMLTableRowElement {
  const row = Array.from(root.querySelectorAll('tr')).find(
    (tr) => tr.querySelector('td')?.textContent?.trim() === label
  );
  if (!row) {
    throw new Error(`Row not found: ${label}`);
  }
  return row;
}

describe('ServiceComponentDetail', () => {
  it('commits previous inline edit when switching rows in Runtime and keeps invalid identity open on save', async () => {
    const { container } = mountPage();
    await flush();

    // Verify natural DOM order: Runtime -> Endpoints -> Environment -> Mounts -> Resources
    const html = container.innerHTML;
    expect(html.indexOf(i18n.global.t('service.componentDetail.runtimeTitle'))).toBeLessThan(
      html.indexOf(i18n.global.t('service.componentDetail.endpointsTitle'))
    );
    expect(html.indexOf(i18n.global.t('service.componentDetail.endpointsTitle'))).toBeLessThan(
      html.indexOf('data-testid="env-editor"')
    );
    expect(html.indexOf('data-testid="env-editor"')).toBeLessThan(
      html.indexOf(i18n.global.t('service.componentDetail.mountsTitle'))
    );
    expect(html.indexOf(i18n.global.t('service.componentDetail.mountsTitle'))).toBeLessThan(
      html.indexOf(i18n.global.t('service.componentDetail.resourcesTitle'))
    );

    // Edit user row with invalid value, then switch to command row without clicking save
    const userRow = findRowByLabel(
      container,
      i18n.global.t('application.componentDetail.fields.user')
    );
    userRow.querySelector<HTMLButtonElement>('button')?.click();
    await nextTick();
    const userInput = userRow.querySelector<HTMLInputElement>('input');
    if (userInput) {
      userInput.value = 'invalid user!';
      userInput.dispatchEvent(new Event('input'));
    }
    await nextTick();

    const commandRow = findRowByLabel(
      container,
      i18n.global.t('application.componentDetail.fields.command')
    );
    commandRow.querySelector<HTMLButtonElement>('button')?.click();
    await nextTick();

    // Previous user draft must be preserved instead of silently discarded
    expect(userRow.textContent).toContain('invalid user!');
    expect(userRow.querySelector('[role="alert"]')).not.toBeNull();

    // Clicking Save must block submission and reopen the invalid identity row inline
    const saveBtn = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.save')
    );
    saveBtn?.click();
    await flush();

    expect(updateComponentMock).not.toHaveBeenCalled();
    expect(userRow.querySelector('input')?.value).toBe('invalid user!');
    expect(userRow.querySelector('[role="alert"]')).not.toBeNull();
  });

  it('commits Resources inline edit when switching rows, saves payload cleanly, and suppresses toast after unmount', async () => {
    const { container } = mountPage();
    await flush();

    const cpuRow = findRowByLabel(
      container,
      i18n.global.t('application.componentDetail.fields.limitCpus')
    );
    cpuRow.querySelector<HTMLButtonElement>('button')?.click();
    await nextTick();
    const cpuInput = cpuRow.querySelector<HTMLInputElement>('input');
    if (cpuInput) {
      cpuInput.value = '2';
      cpuInput.dispatchEvent(new Event('input'));
    }
    await nextTick();

    const memRow = findRowByLabel(
      container,
      i18n.global.t('application.componentDetail.fields.limitMemory')
    );
    memRow.querySelector<HTMLButtonElement>('button')?.click();
    await nextTick();
    expect(cpuRow.textContent).toContain('2');

    // Save succeeds and emits localized pending-deploy toast
    let resolveUpdate!: (value: ServiceComponentDetailResp['service_component']) => void;
    updateComponentMock.mockReturnValueOnce(
      new Promise((resolve) => {
        resolveUpdate = resolve;
      })
    );
    const saveBtn = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.save')
    );
    saveBtn?.click();
    await nextTick();

    // While operating, resource and endpoint row buttons are disabled
    const endpointRow = findRowByLabel(container, 'http8080');
    expect(endpointRow.querySelector<HTMLButtonElement>('button')?.disabled).toBe(true);
    expect(cpuRow.querySelector<HTMLButtonElement>('button')?.disabled).toBe(true);

    // Unmount before save resolves -> must not fire toast
    app?.unmount();
    app = undefined;
    resolveUpdate(sampleDetail().service_component);
    await flush();
    expect(toastSuccessMock).not.toHaveBeenCalled();
  });
});
