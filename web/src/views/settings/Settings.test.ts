// @vitest-environment happy-dom
import { createApp, h, nextTick, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ConfigItemResp, SystemConfigResp } from '@/gen/proto/orbit/v1/settings/settings';
import i18n from '@/i18n';
import Settings from './Settings.vue';

const { mockGetConfig, mockUpdateConfig, mockToastSuccess, mockToastWarning, mockToastError } =
  vi.hoisted(() => ({
    mockGetConfig: vi.fn(),
    mockUpdateConfig: vi.fn(),
    mockToastSuccess: vi.fn(),
    mockToastWarning: vi.fn(),
    mockToastError: vi.fn(),
  }));

vi.mock('@/api/settings/settings', () => ({
  settingApi: {
    getConfig: mockGetConfig,
    updateConfig: mockUpdateConfig,
  },
}));

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    hasPermission: () => true,
  }),
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: mockToastSuccess,
    warning: mockToastWarning,
    error: mockToastError,
  }),
}));

vi.mock('@/components/ui/SearchControl.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onUpdate = attrs['onUpdate:modelValue'] as ((val: string) => void) | undefined;
    const onSearch = attrs.onSearch as (() => void) | undefined;
    return h('div', [
      h('input', {
        'data-testid': 'search-input',
        value: props.modelValue,
        disabled: Boolean(props.disabled),
        onInput: (event: Event) => onUpdate?.((event.target as HTMLInputElement).value),
      }),
      h(
        'button',
        { type: 'button', 'data-testid': 'search-btn', onClick: () => onSearch?.() },
        'search'
      ),
    ]);
  },
}));

vi.mock('@/components/ui/AppInput.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onUpdate = attrs['onUpdate:modelValue'] as ((val: string) => void) | undefined;
    return h('input', {
      'data-testid': `input-${String(attrs['aria-label'] ?? '')}`,
      type: attrs.type,
      value: props.modelValue ?? attrs['model-value'],
      placeholder: attrs.placeholder,
      autocomplete: attrs.autocomplete,
      spellcheck: attrs.spellcheck,
      class: attrs.class,
      disabled: Boolean(props.disabled),
      onInput: (event: Event) => onUpdate?.((event.target as HTMLInputElement).value),
    });
  },
}));

vi.mock('@/components/ui/AppTextarea.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onUpdate = attrs['onUpdate:modelValue'] as ((val: string) => void) | undefined;
    return h('textarea', {
      value: props.modelValue ?? attrs['model-value'],
      onInput: (event: Event) => onUpdate?.((event.target as HTMLTextAreaElement).value),
    });
  },
}));

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: () => h('select'),
}));

vi.mock('@/components/ui/SensitiveValue.vue', () => ({
  default: (props: { value?: string; label?: string }) =>
    h('span', { 'data-testid': `sensitive-${props.label ?? ''}` }, `masked:${props.value}`),
}));

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }) => h('span', props.text ?? ''),
}));

vi.mock('@/components/ui/AppLoadingState.vue', () => ({
  default: () => h('div', { 'data-testid': 'loading' }, 'loading'),
}));

vi.mock('@/components/ui/AppEmptyState.vue', () => ({
  default: (props: { message?: string }) => h('div', { 'data-testid': 'empty' }, props.message),
}));

vi.mock('./components/SettingResetDialog.vue', () => ({
  default: () => h('div', { 'data-testid': 'reset-dialog' }),
}));

function makeItem(overrides: Partial<ConfigItemResp> = {}): ConfigItemResp {
  return {
    key: 'server.port',
    value: 8080,
    default: 8080,
    is_overridden: false,
    secret: false,
    description: 'Server port',
    override_value: undefined,
    next_value: undefined,
    type: 'integer',
    pending_restart: false,
    value_source: 'default',
    default_source: 'default',
    next_source: 'default',
    next_value_known: true,
    ...overrides,
  };
}

function makeConfig(items: ConfigItemResp[], revision = 'rev-1'): SystemConfigResp {
  return {
    items,
    revision,
    pending_restart: items.some((i) => i.pending_restart),
    next_config_error: '',
  };
}

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

describe('Settings', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    vi.resetAllMocks();
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    unmount?.();
    unmount = undefined;
    container.remove();
  });

  function mountPage() {
    const app = createApp({ render: () => h(Settings) });
    app.use(i18n);
    app.mount(container);
    unmount = () => app.unmount();
  }

  it('shows inline retry on load error without toast and distinguishes noConfig vs noMatch empty states', async () => {
    mockGetConfig
      .mockRejectedValueOnce(new Error('load boom'))
      .mockResolvedValueOnce(makeConfig([]))
      .mockResolvedValueOnce(makeConfig([makeItem({ key: 'server.port' })]));

    mountPage();
    await flush();

    expect(mockToastError).not.toHaveBeenCalled();
    expect(container.querySelector('[role="alert"]')?.textContent).toContain('load boom');

    const retryBtn = Array.from(container.querySelectorAll('button')).find(
      (btn) => btn.textContent?.trim() === i18n.global.t('common.retry')
    );
    retryBtn?.click();
    await flush();

    expect(container.querySelector('[data-testid="empty"]')?.textContent).toContain(
      i18n.global.t('settings.noConfig')
    );

    const refreshBtn = Array.from(container.querySelectorAll('button')).find((btn) =>
      btn.textContent?.includes(i18n.global.t('common.refresh'))
    );
    refreshBtn?.click();
    await flush();

    const searchInput = container.querySelector('[data-testid="search-input"]') as HTMLInputElement;
    searchInput.value = 'nonexistent';
    searchInput.dispatchEvent(new Event('input'));
    (container.querySelector('[data-testid="search-btn"]') as HTMLButtonElement).click();
    await nextTick();

    expect(container.querySelector('[data-testid="empty"]')?.textContent).toContain(
      i18n.global.t('settings.noMatch')
    );
  });

  it('starts secret edit empty without prefill, does not mask empty secret, and renders pending_restart next value', async () => {
    mockGetConfig.mockResolvedValueOnce(
      makeConfig([
        makeItem({
          key: 'security.empty_secret',
          type: 'string',
          secret: true,
          value: '',
          default: '',
        }),
        makeItem({
          key: 'security.api_key',
          type: 'string',
          secret: true,
          value: 'secret-value',
          default: '',
          pending_restart: true,
          next_value: 'next-secret',
          next_value_known: true,
        }),
      ])
    );

    mountPage();
    await flush();

    expect(container.querySelector('[data-testid="sensitive-security.empty_secret"]')).toBeNull();
    expect(container.querySelector('[data-testid="sensitive-security.api_key"]')).not.toBeNull();
    expect(container.textContent).toContain('masked:next-secret');

    const editBtn = container.querySelector(
      `button[aria-label="${i18n.global.t('settings.editSetting', { key: 'security.api_key' })}"]`
    ) as HTMLButtonElement;
    editBtn.click();
    await nextTick();

    const secretInput = container.querySelector(
      '[data-testid="input-security.api_key"]'
    ) as HTMLInputElement;
    expect(secretInput.value).toBe('');
    expect(secretInput.type).toBe('password');
    expect(secretInput.placeholder).toBe(i18n.global.t('common.emptyKeepUnchanged'));
    expect(secretInput.getAttribute('autocomplete')).toBe('new-password');
    expect(secretInput.getAttribute('spellcheck')).toBe('false');

    const form = container.querySelector('form') as HTMLFormElement;
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await flush();
    expect(mockUpdateConfig).not.toHaveBeenCalled();
  });

  it('reveals hidden invalid drafts on save and surfaces refresh recovery on 409 revision conflict', async () => {
    mockGetConfig
      .mockResolvedValueOnce(
        makeConfig([
          makeItem({ key: 'server.port', type: 'integer', value: 8080 }),
          makeItem({ key: 'server.host', type: 'string', value: '0.0.0.0' }),
        ])
      )
      .mockResolvedValueOnce(
        makeConfig([makeItem({ key: 'server.port', type: 'integer', value: 8081 })], 'rev-2')
      );
    mockUpdateConfig.mockRejectedValueOnce(
      Object.assign(new Error('conflict'), { status: 409, code: 'settings_revision_conflict' })
    );

    mountPage();
    await flush();

    const editPortBtn = container.querySelector(
      `button[aria-label="${i18n.global.t('settings.editSetting', { key: 'server.port' })}"]`
    ) as HTMLButtonElement;
    editPortBtn.click();
    await nextTick();

    const portInput = container.querySelector(
      '[data-testid="input-server.port"]'
    ) as HTMLInputElement;
    portInput.value = 'not-an-int';
    portInput.dispatchEvent(new Event('input'));
    await nextTick();

    const searchInput = container.querySelector('[data-testid="search-input"]') as HTMLInputElement;
    searchInput.value = 'server.host';
    searchInput.dispatchEvent(new Event('input'));
    (container.querySelector('[data-testid="search-btn"]') as HTMLButtonElement).click();
    await nextTick();

    const form = container.querySelector('form') as HTMLFormElement;
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await nextTick();

    expect(mockUpdateConfig).not.toHaveBeenCalled();
    expect(container.querySelector('[data-testid="input-server.port"]')).not.toBeNull();
    expect(container.textContent).toContain(i18n.global.t('settings.integerRequired'));

    const visiblePortInput = container.querySelector(
      '[data-testid="input-server.port"]'
    ) as HTMLInputElement;
    visiblePortInput.value = '9090';
    visiblePortInput.dispatchEvent(new Event('input'));
    await nextTick();

    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await flush();

    expect(mockUpdateConfig).toHaveBeenCalledWith(
      {
        revision: 'rev-1',
        updates: [{ key: 'server.port', value: 9090 }],
        reset_keys: [],
      },
      expect.any(AbortSignal)
    );
    expect(container.textContent).toContain(i18n.global.t('settings.conflictHint'));
  });
});
