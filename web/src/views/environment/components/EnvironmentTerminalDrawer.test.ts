// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, ref, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';
import EnvironmentTerminalDrawer from './EnvironmentTerminalDrawer.vue';

const {
  mockTerminalTicket,
  mockEffectiveTheme,
  mockTerminalState,
  mockFitAddonState,
  mockSockets,
  mockResizeObservers,
} = vi.hoisted(() => ({
  mockTerminalTicket: vi.fn(),
  mockEffectiveTheme: { value: 'light' as 'light' | 'dark' },
  mockTerminalState: {
    cols: 80,
    rows: 24,
    options: { theme: {} as Record<string, string> },
    dataCallback: undefined as ((value: string) => void) | undefined,
    dataDispose: vi.fn(),
    loadAddon: vi.fn(),
    open: vi.fn(),
    reset: vi.fn(),
    write: vi.fn(),
    focus: vi.fn(),
    blur: vi.fn(),
    dispose: vi.fn(),
  },
  mockFitAddonState: {
    fit: vi.fn(),
    dispose: vi.fn(),
  },
  mockSockets: [] as Array<{
    url: string | URL;
    protocols: string | string[] | undefined;
    readyState: number;
    binaryType: string;
    sent: unknown[];
    closed: boolean;
    onopen: ((event: Event) => void) | null;
    onmessage: ((event: MessageEvent<string | ArrayBuffer>) => void) | null;
    onerror: ((event: Event) => void) | null;
    onclose: ((event: CloseEvent) => void) | null;
    send: (data: unknown) => void;
    close: () => void;
  }>,
  mockResizeObservers: [] as Array<{
    callback: () => void;
    observe: ReturnType<typeof vi.fn>;
    disconnect: ReturnType<typeof vi.fn>;
  }>,
}));

vi.mock('@xterm/xterm/css/xterm.css', () => ({}));

vi.mock('@xterm/xterm', () => ({
  Terminal: class {
    options = mockTerminalState.options;
    get cols() {
      return mockTerminalState.cols;
    }
    get rows() {
      return mockTerminalState.rows;
    }
    loadAddon = mockTerminalState.loadAddon;
    open = mockTerminalState.open;
    reset = mockTerminalState.reset;
    write = mockTerminalState.write;
    focus = mockTerminalState.focus;
    blur = mockTerminalState.blur;
    dispose = mockTerminalState.dispose;
    onData(callback: (value: string) => void) {
      mockTerminalState.dataCallback = callback;
      return { dispose: mockTerminalState.dataDispose };
    }
  },
}));

vi.mock('@xterm/addon-fit', () => ({
  FitAddon: class {
    fit = mockFitAddonState.fit;
    dispose = mockFitAddonState.dispose;
  },
}));

vi.mock('@/api/project/environment', () => ({
  projectEnvironmentApi: {
    terminalTicket: mockTerminalTicket,
  },
}));

const themeRef = ref<'light' | 'dark'>('light');
vi.mock('@/composables/useTheme', () => ({
  useTheme: () => ({
    effectiveTheme: themeRef,
  }),
}));

vi.mock('@/components/ui/AppDrawer.vue', () => ({
  default: (props: Record<string, unknown>, { slots }: SetupContext) => {
    if (!props.open) {
      return null;
    }
    return h('div', { 'data-testid': 'terminal-drawer' }, [
      slots.title?.(),
      slots.actions?.(),
      slots.default?.(),
    ]);
  },
}));

class FakeWebSocket {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSING = 2;
  static readonly CLOSED = 3;

  url: string | URL;
  protocols: string | string[] | undefined;
  readyState = FakeWebSocket.CONNECTING;
  binaryType = 'blob';
  sent: unknown[] = [];
  closed = false;
  onopen: ((event: Event) => void) | null = null;
  onmessage: ((event: MessageEvent<string | ArrayBuffer>) => void) | null = null;
  onerror: ((event: Event) => void) | null = null;
  onclose: ((event: CloseEvent) => void) | null = null;

  constructor(url: string | URL, protocols?: string | string[]) {
    this.url = url;
    this.protocols = protocols;
    mockSockets.push(this);
  }

  send(data: unknown) {
    this.sent.push(data);
  }

  close() {
    this.closed = true;
    this.readyState = FakeWebSocket.CLOSED;
  }
}

class FakeResizeObserver {
  callback: () => void;
  observe = vi.fn();
  disconnect = vi.fn();
  constructor(callback: () => void) {
    this.callback = callback;
    mockResizeObservers.push(this);
  }
}

async function flush() {
  for (let i = 0; i < 4; i += 1) {
    await Promise.resolve();
    await nextTick();
  }
}

const originalWebSocket = globalThis.WebSocket;
const originalResizeObserver = globalThis.ResizeObserver;
const originalRAF = globalThis.requestAnimationFrame;
const originalCancelRAF = globalThis.cancelAnimationFrame;

describe('EnvironmentTerminalDrawer', () => {
  const containers: HTMLElement[] = [];
  let rafQueue: Array<{ id: number; cb: FrameRequestCallback }> = [];
  let nextRafId = 1;

  function mountDrawer(initialOpen = true) {
    const container = document.createElement('div');
    document.body.appendChild(container);
    containers.push(container);
    const props = reactive({
      open: initialOpen,
      projectId: 'proj-1',
      targetType: 'ssh',
      accessName: 'Primary',
      host: '10.0.0.1',
      username: 'root',
    });
    const app = createApp(() =>
      h(EnvironmentTerminalDrawer, {
        ...props,
        'onUpdate:open': (next: boolean) => {
          props.open = next;
        },
      })
    );
    app.use(i18n);
    app.mount(container);
    return { container, props, unmount: () => app.unmount() };
  }

  beforeEach(() => {
    vi.clearAllMocks();
    themeRef.value = 'light';
    mockEffectiveTheme.value = 'light';
    mockTerminalState.cols = 80;
    mockTerminalState.rows = 24;
    mockTerminalState.dataCallback = undefined;
    mockSockets.length = 0;
    mockResizeObservers.length = 0;
    rafQueue = [];
    nextRafId = 1;

    vi.stubGlobal('WebSocket', FakeWebSocket);
    vi.stubGlobal('ResizeObserver', FakeResizeObserver);
    vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => {
      const id = nextRafId++;
      rafQueue.push({ id, cb });
      return id;
    });
    vi.stubGlobal('cancelAnimationFrame', (id: number) => {
      rafQueue = rafQueue.filter((item) => item.id !== id);
    });
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({
      width: 640,
      height: 400,
      top: 0,
      left: 0,
      right: 640,
      bottom: 400,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    });
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    vi.stubGlobal('WebSocket', originalWebSocket);
    vi.stubGlobal('ResizeObserver', originalResizeObserver);
    vi.stubGlobal('requestAnimationFrame', originalRAF);
    vi.stubGlobal('cancelAnimationFrame', originalCancelRAF);
    for (const container of containers.splice(0)) {
      container.remove();
    }
  });

  it('connects with ticket subprotocol, clamps/deduplicates resize, keeps session on hide, syncs theme, and disposes on unmount', async () => {
    mockTerminalTicket.mockResolvedValueOnce({ ticket: 'abc123' });
    mockTerminalState.cols = 999;
    mockTerminalState.rows = 300;

    const { container, props, unmount } = mountDrawer(true);
    await flush();

    expect(mockTerminalTicket).toHaveBeenCalledWith('proj-1', expect.any(AbortSignal));
    expect(mockSockets).toHaveLength(1);
    const socket = mockSockets[0];
    if (!socket) {
      throw new Error('Expected WebSocket instance');
    }
    expect(socket.protocols).toEqual(['orbit-terminal-v1', 'ticket.abc123']);
    expect(container.querySelector('[role="region"]')).not.toBeNull();

    // Open socket and verify clamped resize + deduplication via rAF batching
    socket.readyState = FakeWebSocket.OPEN;
    socket.onopen?.(new Event('open'));
    expect(socket.sent).toEqual([JSON.stringify({ type: 'resize', cols: 500, rows: 200 })]);

    // Trigger two observer callbacks with same size -> coalesced into one rAF, deduplicated
    mockResizeObservers[0]?.callback();
    mockResizeObservers[0]?.callback();
    expect(rafQueue).toHaveLength(1);
    rafQueue.shift()?.cb(0);
    expect(socket.sent).toHaveLength(1);

    // Ready + binary receive + user input binary send
    socket.onmessage?.({ data: JSON.stringify({ type: 'ready' }) } as MessageEvent<string>);
    await flush();
    expect(mockTerminalState.focus).toHaveBeenCalledTimes(1);

    const payload = new Uint8Array([104, 105]).buffer;
    socket.onmessage?.({ data: payload } as MessageEvent<ArrayBuffer>);
    expect(mockTerminalState.write).toHaveBeenCalledWith(new Uint8Array([104, 105]));

    mockTerminalState.dataCallback?.('ls');
    expect(socket.sent).toHaveLength(2);
    expect(socket.sent[1]).toBeInstanceOf(Uint8Array);

    // Closing drawer only hides — keeps WS alive and does not dispose terminal
    props.open = false;
    await flush();
    expect(socket.closed).toBe(false);
    expect(mockTerminalState.dispose).not.toHaveBeenCalled();

    // Reopening focuses connected terminal
    props.open = true;
    await flush();
    expect(mockTerminalState.focus).toHaveBeenCalledTimes(2);

    // Theme update syncs terminal options
    themeRef.value = 'dark';
    await flush();
    expect(mockTerminalState.options.theme.background).toBe('#0a0a0d');

    // Unmount disposes listener, fitAddon, terminal, and closes socket with unbound handlers
    unmount();
    expect(socket.closed).toBe(true);
    expect(socket.onclose).toBeNull();
    expect(mockTerminalState.dataDispose).toHaveBeenCalledTimes(1);
    expect(mockFitAddonState.dispose).toHaveBeenCalledTimes(1);
    expect(mockTerminalState.dispose).toHaveBeenCalledTimes(1);
  });

  it('aborts pending ticket on explicit disconnect and marks pre-ready close, connection_failed, invalid JSON, and timeout as failed', async () => {
    vi.useFakeTimers();

    // 1. Pending ticket aborted on disconnect (NOT on drawer hide)
    mockTerminalTicket.mockReturnValueOnce(new Promise(() => {}));
    const { container, props, unmount } = mountDrawer(true);
    await flush();

    const firstSignal = mockTerminalTicket.mock.calls[0]?.[1] as AbortSignal;
    expect(firstSignal.aborted).toBe(false);

    props.open = false;
    await flush();
    expect(firstSignal.aborted).toBe(false);

    props.open = true;
    await flush();
    const disconnectBtn = container.querySelector<HTMLButtonElement>(
      `button[aria-label="${i18n.global.t('project.environment.terminal.disconnect')}"]`
    );
    disconnectBtn?.click();
    await flush();
    expect(firstSignal.aborted).toBe(true);

    // 2. connection_failed closes socket and renders role="alert"
    mockTerminalTicket.mockResolvedValueOnce({ ticket: 't-2' });
    const reconnectBtn = container.querySelector<HTMLButtonElement>(
      `button[aria-label="${i18n.global.t('project.environment.terminal.reconnect')}"]`
    );
    reconnectBtn?.click();
    await flush();

    const ws2 = mockSockets.at(-1);
    ws2?.onmessage?.({
      data: JSON.stringify({ type: 'connection_failed' }),
    } as MessageEvent<string>);
    await flush();
    expect(ws2?.closed).toBe(true);
    expect(ws2?.onclose).toBeNull();
    expect(container.querySelector('[role="alert"]')).not.toBeNull();

    // 3. Invalid JSON control frame closes socket and enters failed state
    mockTerminalTicket.mockResolvedValueOnce({ ticket: 't-3' });
    container
      .querySelector<HTMLButtonElement>(
        `button[aria-label="${i18n.global.t('project.environment.terminal.reconnect')}"]`
      )
      ?.click();
    await flush();
    const ws3 = mockSockets.at(-1);
    ws3?.onmessage?.({ data: '{bad-json' } as MessageEvent<string>);
    await flush();
    expect(ws3?.closed).toBe(true);
    expect(container.querySelector('[role="alert"]')).not.toBeNull();

    // 4. Pre-ready onclose transitions connecting -> failed
    mockTerminalTicket.mockResolvedValueOnce({ ticket: 't-4' });
    container
      .querySelector<HTMLButtonElement>(
        `button[aria-label="${i18n.global.t('project.environment.terminal.reconnect')}"]`
      )
      ?.click();
    await flush();
    const ws4 = mockSockets.at(-1);
    ws4?.onclose?.(new Event('close') as CloseEvent);
    await flush();
    expect(container.querySelector('[role="alert"]')?.textContent).toContain(
      i18n.global.t('project.environment.terminal.connectionFailed')
    );

    // 5. 20s timeout transitions to failed with timeout message
    mockTerminalTicket.mockResolvedValueOnce({ ticket: 't-5' });
    container
      .querySelector<HTMLButtonElement>(
        `button[aria-label="${i18n.global.t('project.environment.terminal.reconnect')}"]`
      )
      ?.click();
    await flush();
    await vi.advanceTimersByTimeAsync(20_000);
    await flush();
    expect(container.querySelector('[role="alert"]')?.textContent).toContain(
      i18n.global.t('project.environment.terminal.connectionTimedOut')
    );

    unmount();
  });
});
