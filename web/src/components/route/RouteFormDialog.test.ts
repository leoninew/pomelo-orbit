// @vitest-environment happy-dom
import { createApp, h, nextTick, ref, type SetupContext } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import i18n, { setLocale } from '@/i18n';
import RouteFormDialog from './RouteFormDialog.vue';

const { mockServicesLoad, mockGetConfig } = vi.hoisted(() => ({
  mockServicesLoad: vi.fn(),
  mockGetConfig: vi.fn(),
}));

vi.mock('@/stores/project', () => ({
  useProjectStore: () => ({
    activeProjectId: 'proj-1',
  }),
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: vi.fn(),
    error: vi.fn(),
  }),
}));

vi.mock('@/composables/useRouteTargetServices', () => ({
  useRouteTargetServices: () => ({
    services: ref([]),
    load: mockServicesLoad,
  }),
}));

vi.mock('@/api/route/traefik', () => ({
  traefikRouteApi: {
    getConfig: mockGetConfig,
  },
}));

vi.mock('@/api/route/route', () => ({
  routeApi: {
    create: vi.fn(),
    update: vi.fn(),
  },
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: SetupContext) =>
    props.open ? h('div', { class: 'mock-dialog' }, [slots.default?.(), slots.footer?.()]) : null,
}));

vi.mock('@/components/ui/AppSwitch.vue', () => ({
  default: (
    props: { modelValue?: boolean; 'model-value'?: boolean; disabled?: boolean },
    { attrs }: SetupContext
  ) => {
    const checked = Boolean(props.modelValue ?? props['model-value']);
    return h('button', {
      type: 'button',
      role: 'switch',
      'aria-checked': String(checked),
      'aria-label': attrs['aria-label'] as string | undefined,
      disabled: Boolean(props.disabled),
      onClick: () => {
        const handler = attrs['onUpdate:modelValue'] as ((value: boolean) => void) | undefined;
        handler?.(!checked);
      },
    });
  },
}));

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: (
    props: {
      id?: string;
      modelValue?: string;
      'model-value'?: string;
      disabled?: boolean;
      options?: Array<{ value: string; label: string; disabled?: boolean }>;
    },
    { attrs }: SetupContext
  ) =>
    h(
      'select',
      {
        id: props.id,
        value: props.modelValue ?? props['model-value'] ?? '',
        disabled: Boolean(props.disabled),
        onChange: (event: Event) => {
          const handler = attrs['onUpdate:modelValue'] as ((value: string) => void) | undefined;
          handler?.((event.target as HTMLSelectElement).value);
        },
      },
      (props.options ?? []).map((option) =>
        h('option', { value: option.value, disabled: Boolean(option.disabled) }, option.label)
      )
    ),
}));

vi.mock('@/components/route/RouteManagedTargetSelect.vue', () => ({
  default: () => h('div', { 'data-testid': 'managed-target-select' }),
}));

vi.mock('@/components/route/RouteCertificateSummaryCard.vue', () => ({
  default: () => h('div', { 'data-testid': 'cert-summary' }),
}));

async function flush() {
  await Promise.resolve();
  await Promise.resolve();
  await nextTick();
}

describe('RouteFormDialog', () => {
  beforeEach(() => {
    setLocale('zh-CN');
    mockServicesLoad.mockReset().mockResolvedValue(undefined);
    mockGetConfig.mockReset().mockResolvedValue({
      external_domain: 'example.com',
      internal_domain: 'internal.local',
      http01_available: true,
      dns01_available: false,
      acme_challenge_hint: '',
    });
  });

  it('toggles custom target URL input via AppSwitch and hides HTTP custom switch when switching to tcp', async () => {
    const container = document.createElement('div');
    document.body.appendChild(container);
    const app = createApp(() => h(RouteFormDialog, { open: true }));
    app.use(i18n);
    app.mount(container);

    try {
      await flush();

      const switches = Array.from(container.querySelectorAll<HTMLButtonElement>('[role="switch"]'));
      const customSwitch = switches.find(
        (btn) => btn.getAttribute('aria-label') === i18n.global.t('route.advancedCustomTarget')
      );
      expect(customSwitch).toBeDefined();
      expect(customSwitch?.getAttribute('aria-checked')).toBe('false');
      expect(container.querySelector('#route-form-target-url')).toBeNull();

      customSwitch?.click();
      await nextTick();
      expect(customSwitch?.getAttribute('aria-checked')).toBe('true');
      expect(container.querySelector('#route-form-target-url')).not.toBeNull();

      // Switch protocol from http to tcp hides custom target switch and URL field
      const protocolSelect = container.querySelector<HTMLSelectElement>('#route-form-protocol');
      expect(protocolSelect).not.toBeNull();
      if (protocolSelect) {
        protocolSelect.value = 'tcp';
        protocolSelect.dispatchEvent(new Event('change'));
        await nextTick();
      }
      expect(container.querySelector('#route-form-target-url')).toBeNull();
      const afterSwitch = Array.from(
        container.querySelectorAll<HTMLButtonElement>('[role="switch"]')
      ).find(
        (btn) => btn.getAttribute('aria-label') === i18n.global.t('route.advancedCustomTarget')
      );
      expect(afterSwitch).toBeUndefined();
    } finally {
      app.unmount();
      container.remove();
    }
  });

  it('falls back from letsencrypt mode to the first enabled mode when switching to an internal domain', async () => {
    const container = document.createElement('div');
    document.body.appendChild(container);
    const app = createApp(() => h(RouteFormDialog, { open: true }));
    app.use(i18n);
    app.mount(container);

    try {
      await flush();

      const domainInput = container.querySelector<HTMLInputElement>('#route-form-domain');
      const httpsSelect = container.querySelector<HTMLSelectElement>('#route-form-https-mode');
      expect(domainInput).not.toBeNull();
      expect(httpsSelect).not.toBeNull();
      if (!domainInput || !httpsSelect) {
        return;
      }

      domainInput.value = 'app.example.com';
      domainInput.dispatchEvent(new Event('input'));
      await nextTick();

      httpsSelect.value = 'letsencrypt_http';
      httpsSelect.dispatchEvent(new Event('change'));
      await nextTick();
      expect(httpsSelect.value).toBe('letsencrypt_http');

      domainInput.value = 'app.local';
      domainInput.dispatchEvent(new Event('input'));
      await nextTick();
      await nextTick();
      expect(httpsSelect.value).toBe('http');
    } finally {
      app.unmount();
      container.remove();
    }
  });
});
