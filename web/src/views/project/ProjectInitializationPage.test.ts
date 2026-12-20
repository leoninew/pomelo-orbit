// @vitest-environment happy-dom
import { createPinia, setActivePinia } from 'pinia';
import { createApp, h, nextTick, reactive, type FunctionalComponent, type SetupContext } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { projectInitializationApi } from '@/api/project/initialization';
import { projectApi } from '@/api/project/project';
import type { ProjectInitializationStatusResp } from '@/gen/proto/orbit/v1/project_initialization/project_initialization';
import i18n from '@/i18n';
import ProjectInitializationPage from './ProjectInitializationPage.vue';

const { routerPush, routerReplace, routeState, toastSuccess, toastError, toastWarning } =
  vi.hoisted(() => ({
    routerPush: vi.fn(),
    routerReplace: vi.fn(),
    routeState: {
      params: { id: 'proj-1' } as Record<string, string>,
      query: {} as Record<string, string | undefined>,
    },
    toastSuccess: vi.fn(),
    toastError: vi.fn(),
    toastWarning: vi.fn(),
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
  class MockApiError extends Error {
    code: string;
    constructor(message: string, code = '') {
      super(message);
      this.code = code;
    }
  }
  return {
    ...actual,
    ApiError: MockApiError,
    default: { get: vi.fn(), post: vi.fn() },
    remoteRequestConfig: vi.fn((config: Record<string, unknown>) => config),
  };
});

vi.mock('reka-ui', () => {
  const spanSlot = (_: unknown, { slots }: SetupContext) => h('span', slots.default?.());
  return {
    StepperRoot: (
      props: { 'onUpdate:modelValue'?: (value: number) => void },
      { slots }: SetupContext
    ) =>
      h('div', { 'data-stepper': 'true' }, [
        h(
          'button',
          {
            type: 'button',
            'data-go-step-1': 'true',
            onClick: () => props['onUpdate:modelValue']?.(1),
          },
          'step1'
        ),
        h(
          'button',
          {
            type: 'button',
            'data-go-step-2': 'true',
            onClick: () => props['onUpdate:modelValue']?.(2),
          },
          'step2'
        ),
        slots.default?.(),
      ]),
    StepperItem: (
      props: { step?: number; completed?: boolean; disabled?: boolean },
      { slots }: SetupContext
    ) =>
      h(
        'div',
        { 'data-step': String(props.step), 'data-disabled': String(Boolean(props.disabled)) },
        slots.default?.({ state: props.completed ? 'completed' : 'inactive' })
      ),
    StepperTrigger: (_: unknown, { slots }: SetupContext) =>
      h('button', { type: 'button' }, slots.default?.()),
    StepperIndicator: spanSlot,
    StepperTitle: spanSlot,
    StepperDescription: spanSlot,
    StepperSeparator: () => h('div'),
  };
});

vi.mock('@/api/project/project', () => ({
  projectApi: {
    get: vi.fn(),
  },
}));

vi.mock('@/api/project/initialization', () => ({
  projectInitializationApi: {
    getStatus: vi.fn(),
    saveEnvironment: vi.fn(),
    prepareSSHEnvironment: vi.fn(),
    probeEnvironment: vi.fn(),
    createGateway: vi.fn(),
  },
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: toastSuccess,
    error: toastError,
    warning: toastWarning,
  }),
}));

vi.mock('@/components/environment/EnvironmentTargetFields.vue', () => ({
  default: (props: {
    modelValue?: Record<string, string>;
    'model-value'?: Record<string, string>;
  }) => {
    const model = props.modelValue ?? props['model-value'];
    return h('div', { 'data-env-fields': 'true' }, [
      h('input', {
        id: 'stub-host',
        value: model?.host ?? '',
        onInput: (event: Event) => {
          if (model) {
            model.host = (event.target as HTMLInputElement).value;
          }
        },
      }),
    ]);
  },
}));

vi.mock('@/components/project/SshInitializationCommandDialog.vue', () => ({
  default: (props: { open?: boolean; command?: string; error?: string }) =>
    props.open
      ? h('div', { 'data-ssh-dialog': 'true' }, [
          h('pre', { 'data-ssh-command': 'true' }, props.command ?? ''),
          props.error ? h('p', { 'data-ssh-error': 'true' }, props.error) : null,
        ])
      : null,
}));

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: (props: {
    id?: string;
    modelValue?: string | number;
    'model-value'?: string | number;
    disabled?: boolean;
    resetValue?: string | number;
    'reset-value'?: string | number;
    'onUpdate:modelValue'?: (value: string) => void;
  }) => {
    const reset = props.resetValue ?? props['reset-value'];
    return h('select', {
      id: props.id,
      value: props.modelValue ?? props['model-value'] ?? '',
      disabled: props.disabled,
      'data-reset-value': reset === undefined ? '' : String(reset),
      onChange: (event: Event) =>
        props['onUpdate:modelValue']?.((event.target as HTMLSelectElement).value),
    });
  },
}));

const RouterLinkStub: FunctionalComponent = (_, { slots }) => h('a', slots.default?.());

function makeStatus(
  overrides: Partial<ProjectInitializationStatusResp> = {}
): ProjectInitializationStatusResp {
  return {
    status: 'needs_environment',
    defaults: {
      local_workspace_root: '~/.pomelo-orbit',
      local_node_id: 'node-1',
      local_platform: 'linux',
      local_host: 'localhost',
      local_username: 'orbit',
      image: 'traefik:v3',
      rest_api_url: 'http://traefik:8080/api',
      rest_api_host_url: 'http://127.0.0.1:8080/api',
      rest_ready_timeout_seconds: 20,
      internal_domain: 'internal.local',
      external_domain: '',
      default_entrypoint: 'web',
      tls_mode: 'none',
      acme_profile: '',
      acme_email: '',
      has_default_dns_api_token: false,
    },
    environment: {
      id: 'env-1',
      project_id: 'proj-1',
      platform: 'linux',
      workspace_root: '/opt/orbit',
      accesses: [
        {
          id: 'acc-1',
          name: 'SSH Access',
          target_type: 'ssh',
          is_active_on_node: true,
          ssh: {
            host: '10.0.0.1',
            port: 22,
            username: 'ubuntu',
            host_identity_policy: 'negotiated',
          },
          revision: 1,
          last_probe_revision: 1,
          last_probe_status: 'failed',
          last_probe_diagnostic: 'Docker daemon unreachable',
          last_probe_at: '',
          target_may_be_shared: false,
        },
      ],
    },
    ...overrides,
  } as ProjectInitializationStatusResp;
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
  const app = createApp(ProjectInitializationPage);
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

describe('ProjectInitializationPage', () => {
  beforeEach(() => {
    localStorage.clear();
    reactiveRoute.params = { id: 'proj-1' };
    reactiveRoute.query = {};
    routerPush.mockReset();
    routerReplace.mockReset();
    toastSuccess.mockReset();
    toastError.mockReset();
    toastWarning.mockReset();
    vi.mocked(projectApi.get).mockReset();
    vi.mocked(projectInitializationApi.getStatus).mockReset();
    vi.mocked(projectInitializationApi.saveEnvironment).mockReset();
    vi.mocked(projectInitializationApi.prepareSSHEnvironment).mockReset();
    vi.mocked(projectInitializationApi.probeEnvironment).mockReset();
    vi.mocked(projectInitializationApi.createGateway).mockReset();
  });

  it('resolves project name on cold load before generating SSH command', async () => {
    const statusResp = makeStatus();
    vi.mocked(projectApi.get).mockResolvedValue({
      id: 'proj-1',
      name: 'Cold Loaded Project',
      code: 'cold',
      is_active: true,
      created_at: '',
      updated_at: '',
    });
    vi.mocked(projectInitializationApi.getStatus).mockResolvedValueOnce(statusResp);
    vi.mocked(projectInitializationApi.prepareSSHEnvironment).mockResolvedValueOnce({
      status: statusResp,
      public_key: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITestKey',
      key_created_at: '2026-01-01T00:00:00Z',
      source_host: 'orbit.local',
    } as never);

    const view = mountPage();
    await flush();

    const sshBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('project.initialization.sshCommand'))
    );
    sshBtn?.click();
    await flush();

    const commandText = view.container.querySelector('[data-ssh-command]')?.textContent ?? '';
    expect(commandText).toContain('Cold Loaded Project');
    expect(commandText).not.toContain('project=null');
    view.unmount();
  });

  it('renders error probe state when probe failed and skips probe when dirty save fails validation', async () => {
    const statusResp = makeStatus({ status: 'needs_environment' });
    vi.mocked(projectApi.get).mockResolvedValue({
      id: 'proj-1',
      name: 'Alpha',
      code: 'alpha',
      is_active: true,
      created_at: '',
      updated_at: '',
    });
    vi.mocked(projectInitializationApi.getStatus).mockResolvedValueOnce(statusResp);
    vi.mocked(projectInitializationApi.saveEnvironment).mockResolvedValueOnce(statusResp);

    const view = mountPage();
    await flush();

    const form = view.container.querySelector('form') as HTMLFormElement;
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await flush();

    expect(view.container.textContent).toContain(
      i18n.global.t('project.initialization.probeCheckStates.error')
    );
    expect(view.container.querySelector('[role="alert"]')?.textContent).toContain(
      'Docker daemon unreachable'
    );
    view.unmount();

    const needsGateway = makeStatus({ status: 'needs_gateway' });
    vi.mocked(projectInitializationApi.getStatus).mockResolvedValueOnce(needsGateway);
    const dirtyView = mountPage();
    await flush();

    (dirtyView.container.querySelector('[data-go-step-1]') as HTMLButtonElement).click();
    await nextTick();
    const hostInput = dirtyView.container.querySelector('#stub-host') as HTMLInputElement;
    hostInput.value = '';
    hostInput.dispatchEvent(new Event('input'));
    await nextTick();

    (dirtyView.container.querySelector('[data-go-step-2]') as HTMLButtonElement).click();
    await nextTick();
    const probeBtn = Array.from(dirtyView.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('project.initialization.probe'))
    );
    probeBtn?.click();
    await flush();

    expect(projectInitializationApi.saveEnvironment).toHaveBeenCalledTimes(1);
    expect(projectInitializationApi.probeEnvironment).not.toHaveBeenCalled();
    dirtyView.unmount();
  });

  it('clears dependent ACME errors on profile change and ignores ready redirect after unmount', async () => {
    const needsGateway = makeStatus({
      status: 'needs_gateway',
      defaults: {
        ...makeStatus().defaults,
        acme_profile: 'dns',
        acme_email: 'invalid-email',
        has_default_dns_api_token: false,
      } as ProjectInitializationStatusResp['defaults'],
    });
    vi.mocked(projectApi.get).mockResolvedValue({
      id: 'proj-1',
      name: 'Alpha',
      code: 'alpha',
      is_active: true,
      created_at: '',
      updated_at: '',
    });
    vi.mocked(projectInitializationApi.getStatus).mockResolvedValueOnce(needsGateway);

    const view = mountPage();
    await flush();

    expect(
      view.container
        .querySelector('#initialization-gateway-entrypoint')
        ?.getAttribute('data-reset-value')
    ).toBe('web');
    expect(
      view.container
        .querySelector('#initialization-gateway-tls-mode')
        ?.getAttribute('data-reset-value')
    ).toBe('none');

    const form = view.container.querySelector('form') as HTMLFormElement;
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await nextTick();
    expect(view.container.querySelectorAll('[role="alert"]').length).toBeGreaterThanOrEqual(2);

    const acmeSelect = view.container.querySelector(
      '#initialization-gateway-acme-profile'
    ) as HTMLSelectElement;
    acmeSelect.value = '__acme_disabled__';
    acmeSelect.dispatchEvent(new Event('change'));
    await nextTick();
    expect(view.container.querySelectorAll('[role="alert"]').length).toBe(0);
    view.unmount();

    let resolveReady!: (value: ProjectInitializationStatusResp) => void;
    vi.mocked(projectInitializationApi.getStatus).mockReturnValueOnce(
      new Promise<ProjectInitializationStatusResp>((resolve) => {
        resolveReady = resolve;
      })
    );
    const secondView = mountPage();
    secondView.unmount();
    resolveReady(makeStatus({ status: 'ready' }));
    await flush();
    expect(routerReplace).not.toHaveBeenCalled();
  });

  it('submits use_default_dns_api_token when system default token exists and input is blank', async () => {
    const needsGateway = makeStatus({
      status: 'needs_gateway',
      defaults: {
        ...makeStatus().defaults,
        acme_profile: 'dns',
        acme_email: 'ops@example.com',
        has_default_dns_api_token: true,
      } as ProjectInitializationStatusResp['defaults'],
    });
    const readyStatus = makeStatus({ status: 'ready' });
    vi.mocked(projectApi.get).mockResolvedValue({
      id: 'proj-1',
      name: 'Alpha',
      code: 'alpha',
      is_active: true,
      created_at: '',
      updated_at: '',
    });
    vi.mocked(projectInitializationApi.getStatus)
      .mockResolvedValueOnce(needsGateway)
      .mockResolvedValueOnce(needsGateway);
    vi.mocked(projectInitializationApi.createGateway).mockResolvedValueOnce(readyStatus);

    const view = mountPage();
    await flush();

    const label = view.container.querySelector('label[for="initialization-gateway-dns-token"]');
    expect(label?.textContent).not.toContain('*');

    const tokenInput = view.container.querySelector<HTMLInputElement>(
      '#initialization-gateway-dns-token'
    );
    expect(tokenInput?.value).toBe('');
    expect(tokenInput?.getAttribute('autocomplete')).toBe('new-password');
    expect(tokenInput?.getAttribute('spellcheck')).toBe('false');
    expect(tokenInput?.placeholder).toBe(
      i18n.global.t('gateway.placeholders.dnsApiTokenDefaultConfigured')
    );

    const form = view.container.querySelector('form') as HTMLFormElement;
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await flush();

    expect(projectInitializationApi.createGateway).toHaveBeenCalledWith(
      'proj-1',
      expect.objectContaining({
        dns_api_token: '',
        use_default_dns_api_token: true,
      })
    );
    view.unmount();
  });
});
