// @vitest-environment happy-dom
import { createApp, h, nextTick, ref, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { GatewayResp } from '@/gen/proto/orbit/v1/gateway/gateway';
import i18n from '@/i18n';
import type { GatewayConfigSection } from './gatewayConfigForm';

const { updateMock, toastSuccessMock } = vi.hoisted(() => ({
  updateMock: vi.fn(),
  toastSuccessMock: vi.fn(),
}));

vi.mock('@/api/gateway/gateway', () => ({
  gatewayApi: {
    update: updateMock,
  },
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: toastSuccessMock,
    error: vi.fn(),
  }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean; title?: string }, { slots }: { slots: Slots }) =>
    props.open
      ? h('div', { class: 'mock-dialog', 'data-title': props.title }, [
          slots.default?.(),
          slots.footer?.(),
        ])
      : null,
}));

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: (
    props: {
      id?: string;
      modelValue?: string | number;
      options: Array<{ value: string | number; label: string }>;
      invalid?: boolean;
    },
    { emit }: { emit: (event: string, value: string) => void }
  ) =>
    h(
      'select',
      {
        id: props.id,
        value: props.modelValue ?? '',
        'aria-invalid': props.invalid ? 'true' : undefined,
        onChange: (event: Event) =>
          emit('update:modelValue', (event.target as HTMLSelectElement).value),
      },
      props.options.map((option) =>
        h('option', { value: option.value, key: String(option.value) }, option.label)
      )
    ),
}));

import GatewayConfigEditDialogs from './GatewayConfigEditDialogs.vue';

let app: App | undefined;
let target: HTMLDivElement | undefined;

function sampleGateway(overrides: Partial<GatewayResp> = {}): GatewayResp {
  return {
    id: 'gw-1',
    project_id: 'proj-1',
    code: 'gateway',
    name: 'Project Gateway',
    kind: 'gateway',
    rest_api_url: 'http://traefik:8080',
    rest_api_host_url: 'http://127.0.0.1:8080',
    rest_ready_timeout_seconds: 20,
    internal_domain: 'internal.example.test',
    external_domain: 'apps.example.com',
    default_entrypoint: 'web',
    tls_mode: 'none',
    acme_profile: '',
    acme_email: '',
    has_dns_api_token: false,
    created_at: '2026-12-16T00:00:00Z',
    updated_at: '2026-12-16T00:00:00Z',
    config_updated_at: '2026-12-16T00:00:00Z',
    exposures: [],
    service_id: 'svc-1',
    service_code: 'gateway',
    service_status: 'running',
    active_deployment: false,
    version_bindings: [],
    deployment_directory: '/srv/orbit/deployment/gateway',
    directory_target_revision: 1,
    runtime_directory: '/srv/orbit/deployment/gateway',
    runtime_target_revision: 1,
    ...overrides,
  };
}

async function flushPromises() {
  await Promise.resolve();
  await Promise.resolve();
  await nextTick();
}

function setInput(root: ParentNode, selector: string, value: string) {
  const input = root.querySelector<HTMLInputElement>(selector);
  if (!input) {
    throw new Error(`Input not found: ${selector}`);
  }
  input.value = value;
  input.dispatchEvent(new Event('input', { bubbles: true }));
}

function setSelect(root: ParentNode, selector: string, value: string) {
  const select = root.querySelector<HTMLSelectElement>(selector);
  if (!select) {
    throw new Error(`Select not found: ${selector}`);
  }
  select.value = value;
  select.dispatchEvent(new Event('change', { bubbles: true }));
}

function findButton(root: ParentNode, label: string): HTMLButtonElement {
  const button = Array.from(root.querySelectorAll('button')).find(
    (item) => item.textContent?.trim() === label
  );
  if (!button) {
    throw new Error(`Button not found: ${label}`);
  }
  return button;
}

async function mountDialog(
  initialSection: GatewayConfigSection | null,
  gateway: GatewayResp = sampleGateway()
) {
  const section = ref<GatewayConfigSection | null>(initialSection);
  const onSaved = vi.fn();
  const onUpdateBusy = vi.fn();
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () =>
      h(GatewayConfigEditDialogs, {
        section: section.value,
        gateway,
        projectId: 'proj-1',
        'onUpdate:section': (next: GatewayConfigSection | null) => {
          section.value = next;
        },
        'onUpdate:busy': onUpdateBusy,
        onSaved,
      }),
  }).use(i18n);
  app.mount(target);
  await flushPromises();
  return { root: target, section, onSaved, onUpdateBusy };
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  vi.clearAllMocks();
});

describe('GatewayConfigEditDialogs', () => {
  it('validates basicInfo inline, clears error on input, and saves trimmed payload', async () => {
    const updated = sampleGateway({ name: 'Renamed Gateway' });
    updateMock.mockResolvedValue(updated);
    const { root, section, onSaved } = await mountDialog('basicInfo');

    setInput(root, '#gateway-edit-name', '   ');
    await nextTick();
    findButton(root, i18n.global.t('common.confirm')).click();
    await flushPromises();

    expect(updateMock).not.toHaveBeenCalled();
    expect(root.querySelector('#gateway-edit-name-error')?.textContent).toContain(
      i18n.global.t('gateway.validation.nameRequired')
    );

    setInput(root, '#gateway-edit-name', '  Renamed Gateway  ');
    await nextTick();
    expect(root.querySelector('#gateway-edit-name-error')).toBeNull();

    findButton(root, i18n.global.t('common.confirm')).click();
    await flushPromises();

    expect(updateMock).toHaveBeenCalledWith('proj-1', 'gw-1', {
      name: 'Renamed Gateway',
      internal_domain: 'internal.example.test',
      external_domain: 'apps.example.com',
    });
    expect(onSaved).toHaveBeenCalledWith(updated);
    expect(section.value).toBeNull();
    expect(toastSuccessMock).toHaveBeenCalledWith(i18n.global.t('gateway.toast.saveSuccess'));
  });

  it('omits DNS token fields from the modal, blocks DNS-01 when unconfigured, and submits without token', async () => {
    const missingTokenGateway = sampleGateway({
      tls_mode: 'none',
      acme_profile: 'http',
      acme_email: 'ops@example.com',
      has_dns_api_token: false,
    });
    const { root: missingRoot } = await mountDialog('routeCertificates', missingTokenGateway);

    setSelect(missingRoot, '#gateway-edit-acme-profile', 'dns');
    await nextTick();
    expect(missingRoot.querySelector('#gateway-edit-dns-api-token')).toBeNull();
    expect(missingRoot.querySelector('a[href="/p/proj-1/dns/domains"]')).toBeNull();
    expect(missingRoot.textContent).not.toContain(i18n.global.t('gateway.fields.dnsApiToken'));

    findButton(missingRoot, i18n.global.t('common.confirm')).click();
    await flushPromises();
    expect(updateMock).not.toHaveBeenCalled();
    expect(missingRoot.querySelector('#gateway-edit-acme-profile-error')?.textContent).toContain(
      i18n.global.t('gateway.validation.dnsApiTokenRequiredInDomainManagement')
    );

    app?.unmount();
    target?.remove();

    const gateway = sampleGateway({
      tls_mode: 'letsencrypt',
      acme_profile: 'http',
      acme_email: 'ops@example.com',
      has_dns_api_token: true,
    });
    updateMock.mockRejectedValue(new Error('save rejected'));
    const { root, section } = await mountDialog('routeCertificates', gateway);

    setSelect(root, '#gateway-edit-acme-profile', 'dns');
    await nextTick();
    findButton(root, i18n.global.t('common.confirm')).click();
    await flushPromises();

    expect(updateMock).not.toHaveBeenCalled();
    expect(root.querySelector('#gateway-edit-acme-profile-error')?.textContent).toContain(
      i18n.global.t('gateway.validation.tlsModeRequiresHttpProfile')
    );

    setSelect(root, '#gateway-edit-acme-profile', 'http-dns');
    await nextTick();
    findButton(root, i18n.global.t('common.confirm')).click();
    await flushPromises();

    expect(updateMock).toHaveBeenCalledWith('proj-1', 'gw-1', {
      acme_profile: 'http-dns',
      acme_email: 'ops@example.com',
    });
    expect(section.value).toBe('routeCertificates');
    expect(root.textContent).toContain('save rejected');
  });

  it('saves DNS-01 profile without dns_api_token when project DNS token is configured', async () => {
    const gateway = sampleGateway({
      acme_profile: 'dns',
      acme_email: 'ops@example.com',
      has_dns_api_token: true,
    });
    updateMock.mockResolvedValue(gateway);
    const { root, section } = await mountDialog('routeCertificates', gateway);

    expect(root.querySelector('#gateway-edit-dns-api-token')).toBeNull();
    expect(root.textContent).not.toContain(i18n.global.t('gateway.fields.dnsApiToken'));

    findButton(root, i18n.global.t('common.confirm')).click();
    await flushPromises();

    expect(updateMock).toHaveBeenCalledWith('proj-1', 'gw-1', {
      acme_profile: 'dns',
      acme_email: 'ops@example.com',
    });
    expect(section.value).toBeNull();
  });
});
