// @vitest-environment happy-dom
import { createApp, h, nextTick, type App, type SetupContext } from 'vue';
import { createI18n } from 'vue-i18n';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import messages from '@/i18n/locales/en-US';
import MCPHTTPGuideDialog from './MCPHTTPGuideDialog.vue';

const mocks = vi.hoisted(() => ({
  getMcpHttpConfig: vi.fn(),
  toastSuccess: vi.fn(),
  toastError: vi.fn(),
}));

vi.mock('@/api/auth/auth', () => ({
  authApi: {
    getMcpHttpConfig: mocks.getMcpHttpConfig,
  },
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: mocks.toastSuccess,
    error: mocks.toastError,
  }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean; title?: string }, { slots }: SetupContext) =>
    props.open
      ? h('div', { 'data-dialog': 'mcp-http-guide' }, [slots.default?.(), slots.footer?.()])
      : null,
}));

let app: App | undefined;
let target: HTMLDivElement | undefined;

async function flushPromises() {
  await Promise.resolve();
  await nextTick();
  await Promise.resolve();
  await nextTick();
}

function mount(open = true) {
  target = document.createElement('div');
  document.body.append(target);
  app = createApp(MCPHTTPGuideDialog, { open });
  app.use(createI18n({ legacy: false, locale: 'en-US', messages: { 'en-US': messages } }));
  app.mount(target);
  return target;
}

function findButton(root: HTMLElement, text: string) {
  const result = Array.from(root.querySelectorAll('button')).find(
    (item) => item.textContent?.trim() === text
  );
  if (!result) {
    throw new Error(`Missing button: ${text}`);
  }
  return result;
}

beforeEach(() => {
  mocks.getMcpHttpConfig.mockReset();
  mocks.toastSuccess.mockReset();
  mocks.toastError.mockReset();
  window.__CONFIG__ = { publicUrl: 'https://orbit-api.example.com/api/' };
});

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  delete window.__CONFIG__;
  vi.restoreAllMocks();
});

describe('MCPHTTPGuideDialog', () => {
  it('fetches enabled state, displays resolved URL and placeholder snippet, and copies both', async () => {
    mocks.getMcpHttpConfig.mockResolvedValue({ enabled: true, endpoint_path: '/api/mcp' });
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });

    const root = mount(true);
    await flushPromises();

    expect(mocks.getMcpHttpConfig).toHaveBeenCalledTimes(1);
    const endpoint = root.querySelector('[data-testid="mcp-http-endpoint"]')?.textContent?.trim();
    const snippet =
      root.querySelector('[data-testid="mcp-http-config"]')?.textContent?.trim() ?? '';
    expect(endpoint).toBe('https://orbit-api.example.com/api/mcp');
    expect(snippet).toContain('Bearer <YOUR_PAT>');
    expect(root.textContent).toContain(messages.mcpAccessTokens.httpGuide.statusEnabled);

    findButton(root, messages.mcpAccessTokens.httpGuide.copyEndpoint).click();
    await flushPromises();
    expect(writeText).toHaveBeenCalledWith('https://orbit-api.example.com/api/mcp');

    findButton(root, messages.mcpAccessTokens.httpGuide.copyConfig).click();
    await flushPromises();
    expect(writeText).toHaveBeenLastCalledWith(snippet);
    expect(mocks.toastSuccess).toHaveBeenCalledTimes(2);
  });

  it('shows enablement guidance without endpoint or copy buttons when HTTP MCP is disabled', async () => {
    mocks.getMcpHttpConfig.mockResolvedValue({ enabled: false, endpoint_path: '' });

    const root = mount(true);
    await flushPromises();

    expect(root.textContent).toContain(messages.mcpAccessTokens.httpGuide.statusDisabled);
    expect(root.textContent).toContain(messages.mcpAccessTokens.httpGuide.disabledTitle);
    expect(root.textContent).toContain('POMELO_ORBIT_MCP__HTTP__ENABLED=true');
    expect(root.querySelector('[data-testid="mcp-http-endpoint"]')).toBeNull();
    expect(root.querySelector('[data-testid="mcp-http-config"]')).toBeNull();
  });

  it('shows load error and retries cleanly', async () => {
    mocks.getMcpHttpConfig
      .mockRejectedValueOnce(new Error('Network unavailable'))
      .mockResolvedValueOnce({ enabled: true, endpoint_path: '/api/mcp' });

    const root = mount(true);
    await flushPromises();

    expect(root.querySelector('[role="alert"]')?.textContent).toContain('Network unavailable');
    findButton(root, messages.common.retry).click();
    await flushPromises();

    expect(mocks.getMcpHttpConfig).toHaveBeenCalledTimes(2);
    expect(root.querySelector('[data-testid="mcp-http-endpoint"]')?.textContent?.trim()).toBe(
      'https://orbit-api.example.com/api/mcp'
    );
  });

  it('reports clipboard failures without throwing', async () => {
    mocks.getMcpHttpConfig.mockResolvedValue({ enabled: true, endpoint_path: '/api/mcp' });
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: vi.fn().mockRejectedValue(new Error('Denied')) },
      configurable: true,
    });

    const root = mount(true);
    await flushPromises();

    findButton(root, messages.mcpAccessTokens.httpGuide.copyEndpoint).click();
    await flushPromises();

    expect(mocks.toastError).toHaveBeenCalledWith(messages.mcpAccessTokens.copyFailed);
    expect(mocks.toastSuccess).not.toHaveBeenCalled();
  });
});
