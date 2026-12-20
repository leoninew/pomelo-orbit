<template>
  <AppDrawer
    :open="open"
    :title="t('project.environment.terminal.title')"
    :width-class="fullscreen ? 'w-screen' : 'w-[min(960px,100vw)]'"
    body-class="min-h-0 flex-1 overflow-hidden p-0"
    @update:open="emit('update:open', $event)"
  >
    <template #title>
      <span class="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-1">
        <span>{{ t('project.environment.terminal.title') }}</span>
        <span class="min-w-0 break-all text-sm font-normal text-muted-foreground">
          {{ t(`project.environment.targetTypes.${targetType}`) }}
          <span v-if="accessName">· {{ accessName }}</span>
          <span v-if="identity">· {{ identity }}</span>
        </span>
      </span>
    </template>
    <template #actions>
      <button
        type="button"
        class="app-icon-button"
        :title="connectionControlLabel"
        :aria-label="
          t(`project.environment.terminal.${connectionActive ? 'disconnect' : 'reconnect'}`)
        "
        @click="connectionActive ? disconnect() : connect()"
      >
        <LoaderCircle
          v-if="status === 'connecting'"
          class="size-4 animate-spin text-primary"
          aria-hidden="true"
        />
        <Plug
          v-else-if="status === 'connected'"
          class="size-4 text-[var(--orbit-signal-success)]"
          aria-hidden="true"
        />
        <Unplug
          v-else-if="status === 'disconnected'"
          class="size-4 text-muted-foreground"
          aria-hidden="true"
        />
        <CircleAlert v-else class="size-4 text-destructive" aria-hidden="true" />
      </button>
      <span class="sr-only" role="status">
        {{ t(`project.environment.terminal.${status}`) }}
      </span>
      <button
        type="button"
        class="app-icon-button"
        :title="fullscreenControlLabel"
        :aria-label="fullscreenControlLabel"
        :aria-pressed="fullscreen"
        @click="fullscreen = !fullscreen"
      >
        <Minimize v-if="fullscreen" class="size-4" aria-hidden="true" />
        <Maximize v-else class="size-4" aria-hidden="true" />
      </button>
    </template>
    <div class="flex h-full min-h-0 flex-col gap-3 p-6">
      <p
        v-if="detail"
        class="shrink-0 break-words text-sm"
        :class="status === 'failed' ? 'text-destructive' : 'text-muted-foreground'"
        :role="status === 'failed' ? 'alert' : 'status'"
      >
        {{ detail }}
      </p>
      <div
        ref="terminalElement"
        role="region"
        class="min-h-0 flex-1 overflow-hidden rounded-md border border-border bg-background p-2"
        :aria-label="t('project.environment.terminal.title')"
      />
    </div>
  </AppDrawer>
</template>

<script setup lang="ts">
  import '@xterm/xterm/css/xterm.css';
  import { FitAddon } from '@xterm/addon-fit';
  import { Terminal } from '@xterm/xterm';
  import { CircleAlert, LoaderCircle, Maximize, Minimize, Plug, Unplug } from '@lucide/vue';
  import { computed, onBeforeUnmount, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { projectEnvironmentApi } from '@/api/project/environment';
  import AppDrawer from '@/components/ui/AppDrawer.vue';
  import { useTheme } from '@/composables/useTheme';
  import { buildApiUrl } from '@/config';
  import { isAbortError } from '@/utils/api-error';

  const MIN_COLS = 1;
  const MAX_COLS = 500;
  const MIN_ROWS = 1;
  const MAX_ROWS = 200;
  const textEncoder = new TextEncoder();

  const props = defineProps<{
    open: boolean;
    projectId: string;
    targetType: string;
    accessName?: string;
    host: string;
    username: string;
  }>();
  const emit = defineEmits<{ 'update:open': [value: boolean] }>();
  const { t } = useI18n();
  const fullscreen = ref(false);
  const fullscreenControlLabel = computed(() =>
    t(`project.environment.terminal.${fullscreen.value ? 'exitFullscreen' : 'fullscreen'}`)
  );
  const identity = computed(() => [props.username, props.host].filter(Boolean).join('@'));
  const { effectiveTheme } = useTheme();
  const terminalTheme = computed(() =>
    effectiveTheme.value === 'dark'
      ? {
          background: '#0a0a0d',
          foreground: '#d4d4d4',
          cursor: '#d4d4d4',
          selectionBackground: '#264f78',
        }
      : {
          background: '#ffffff',
          foreground: '#333333',
          cursor: '#333333',
          selectionBackground: '#add6ff',
          black: '#000000',
          red: '#cd3131',
          green: '#008000',
          yellow: '#795e26',
          blue: '#0451a5',
          magenta: '#af00db',
          cyan: '#267f99',
          white: '#555555',
          brightBlack: '#666666',
          brightRed: '#e51400',
          brightGreen: '#198a19',
          brightYellow: '#b89500',
          brightBlue: '#0067c0',
          brightMagenta: '#af00db',
          brightCyan: '#168aad',
          brightWhite: '#333333',
        }
  );
  const terminalElement = ref<HTMLElement>();
  const status = ref<'connecting' | 'connected' | 'disconnected' | 'failed'>('connecting');
  const connectionActive = computed(
    () => status.value === 'connected' || status.value === 'connecting'
  );
  const connectionControlLabel = computed(
    () =>
      `${t(`project.environment.terminal.${status.value}`)} - ${t(
        `project.environment.terminal.${connectionActive.value ? 'disconnect' : 'reconnect'}`
      )}`
  );
  const detail = ref('');
  let socket: WebSocket | undefined;
  let ticketAbortController: AbortController | undefined;
  let terminal: Terminal | undefined;
  let terminalContainer: HTMLDivElement | undefined;
  let fitAddon: FitAddon | undefined;
  let dataListener: { dispose(): void } | undefined;
  let observer: ResizeObserver | undefined;
  let fitFrameId: number | undefined;
  let lastSentSize: { cols: number; rows: number } | undefined;
  let connectionTimer: ReturnType<typeof setTimeout> | undefined;
  let generation = 0;

  function clampDimension(value: number, min: number, max: number): number {
    if (!Number.isFinite(value)) {
      return min;
    }
    return Math.min(max, Math.max(min, Math.trunc(value)));
  }

  function clearConnectionTimer() {
    clearTimeout(connectionTimer);
    connectionTimer = undefined;
  }

  function cancelScheduledFit() {
    if (fitFrameId !== undefined && typeof cancelAnimationFrame === 'function') {
      cancelAnimationFrame(fitFrameId);
    }
    fitFrameId = undefined;
  }

  function closeSocket(target?: WebSocket) {
    if (!target) {
      return;
    }
    target.onopen = null;
    target.onmessage = null;
    target.onerror = null;
    target.onclose = null;
    if (target.readyState === WebSocket.CONNECTING || target.readyState === WebSocket.OPEN) {
      target.close();
    }
  }

  function disconnect() {
    clearConnectionTimer();
    cancelScheduledFit();
    ticketAbortController?.abort();
    ticketAbortController = undefined;
    generation++;
    lastSentSize = undefined;
    const currentSocket = socket;
    socket = undefined;
    closeSocket(currentSocket);
    status.value = 'disconnected';
    detail.value = '';
  }

  function dispose() {
    disconnect();
    observer?.disconnect();
    observer = undefined;
    dataListener?.dispose();
    dataListener = undefined;
    fitAddon?.dispose();
    fitAddon = undefined;
    terminal?.dispose();
    terminal = undefined;
    terminalContainer?.remove();
    terminalContainer = undefined;
  }

  function isElementVisible(element: HTMLElement): boolean {
    const rect = element.getBoundingClientRect();
    const width = element.clientWidth || rect.width;
    const height = element.clientHeight || rect.height;
    return width > 0 && height > 0;
  }

  function fit() {
    if (
      !props.open ||
      !terminal ||
      !fitAddon ||
      !terminalElement.value ||
      !isElementVisible(terminalElement.value)
    ) {
      return;
    }
    try {
      fitAddon.fit();
    } catch {
      return;
    }
    const cols = clampDimension(terminal.cols, MIN_COLS, MAX_COLS);
    const rows = clampDimension(terminal.rows, MIN_ROWS, MAX_ROWS);
    if (
      socket?.readyState === WebSocket.OPEN &&
      (!lastSentSize || lastSentSize.cols !== cols || lastSentSize.rows !== rows)
    ) {
      lastSentSize = { cols, rows };
      socket.send(JSON.stringify({ type: 'resize', cols, rows }));
    }
  }

  function scheduleFit() {
    if (!props.open || fitFrameId !== undefined) {
      return;
    }
    if (typeof requestAnimationFrame !== 'function') {
      fit();
      return;
    }
    fitFrameId = requestAnimationFrame(() => {
      fitFrameId = undefined;
      fit();
    });
  }

  async function connect() {
    if (!props.open || !props.projectId || !terminalElement.value) {
      return;
    }
    disconnect();
    const current = generation;
    status.value = 'connecting';
    detail.value = '';
    if (!terminal) {
      terminal = new Terminal({
        cursorBlink: true,
        fontFamily: 'Consolas, "Cascadia Code", monospace',
        fontSize: 12,
        theme: terminalTheme.value,
      });
      fitAddon = new FitAddon();
      terminal.loadAddon(fitAddon);
      // Reka removes drawer content on close; retain xterm's DOM with its session.
      terminalContainer = document.createElement('div');
      terminalContainer.className = 'h-full w-full';
      terminalElement.value.append(terminalContainer);
      terminal.open(terminalContainer);
      dataListener = terminal.onData((value) => {
        if (!props.open || status.value !== 'connected' || socket?.readyState !== WebSocket.OPEN) {
          return;
        }
        const data = textEncoder.encode(value);
        for (let offset = 0; offset < data.length; offset += 16 * 1024) {
          socket.send(data.subarray(offset, offset + 16 * 1024));
        }
      });
      if (typeof ResizeObserver !== 'undefined') {
        observer = new ResizeObserver(scheduleFit);
        observer.observe(terminalElement.value);
      }
    }
    terminal.reset();
    fit();
    const controller = new AbortController();
    ticketAbortController = controller;
    try {
      const { ticket } = await projectEnvironmentApi.terminalTicket(
        props.projectId,
        controller.signal
      );
      if (ticketAbortController === controller) {
        ticketAbortController = undefined;
      }
      if (current !== generation) {
        return;
      }
      const trimmedTicket = ticket?.trim() ?? '';
      if (!trimmedTicket) {
        throw new Error(t('project.environment.terminal.connectionFailed'));
      }
      const url = new URL(buildApiUrl('/api/environment/terminal'), window.location.href);
      url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
      url.searchParams.set('project_id', props.projectId);
      const connection = new WebSocket(url, ['orbit-terminal-v1', `ticket.${trimmedTicket}`]);
      socket = connection;
      lastSentSize = undefined;
      connection.binaryType = 'arraybuffer';
      connectionTimer = setTimeout(() => {
        if (current !== generation) {
          return;
        }
        disconnect();
        status.value = 'failed';
        detail.value = t('project.environment.terminal.connectionTimedOut');
      }, 20_000);
      connection.onopen = () => {
        if (current !== generation) {
          return;
        }
        fit();
      };
      connection.onmessage = (event: MessageEvent<string | ArrayBuffer>) => {
        if (current !== generation) {
          return;
        }
        if (event.data instanceof ArrayBuffer) {
          terminal?.write(new Uint8Array(event.data));
          return;
        }
        try {
          const control = JSON.parse(event.data) as { type: string; code?: number };
          if (control.type === 'ready') {
            clearConnectionTimer();
            status.value = 'connected';
            if (props.open) {
              terminal?.focus();
            }
          } else if (control.type === 'exit') {
            detail.value = t('project.environment.terminal.exited', { code: control.code ?? 0 });
          } else if (control.type === 'connection_failed') {
            clearConnectionTimer();
            status.value = 'failed';
            detail.value = t('project.environment.terminal.connectionFailed');
            if (socket === connection) {
              socket = undefined;
            }
            closeSocket(connection);
          } else if (
            control.type === 'idle_timeout' ||
            control.type === 'access_or_target_changed' ||
            control.type === 'session_limit'
          ) {
            detail.value = t(`project.environment.terminal.${control.type}`);
          }
        } catch {
          clearConnectionTimer();
          status.value = 'failed';
          detail.value = t('project.environment.terminal.connectionFailed');
          if (socket === connection) {
            socket = undefined;
          }
          closeSocket(connection);
        }
      };
      connection.onerror = () => {
        if (current === generation) {
          clearConnectionTimer();
        }
        if (current === generation && !detail.value) {
          status.value = 'failed';
          detail.value = t('project.environment.terminal.connectionFailed');
        }
      };
      connection.onclose = () => {
        if (current === generation) {
          clearConnectionTimer();
          lastSentSize = undefined;
          if (socket === connection) {
            socket = undefined;
          }
          if (status.value === 'connecting') {
            status.value = 'failed';
            if (!detail.value) {
              detail.value = t('project.environment.terminal.connectionFailed');
            }
          } else if (status.value !== 'failed') {
            status.value = 'disconnected';
          }
        }
      };
    } catch (error) {
      if (ticketAbortController === controller) {
        ticketAbortController = undefined;
      }
      if (current !== generation || isAbortError(error)) {
        return;
      }
      status.value = 'failed';
      detail.value =
        error instanceof Error && error.message
          ? error.message
          : t('project.environment.terminal.connectionFailed');
    }
  }

  watch(terminalTheme, (theme) => {
    if (terminal) {
      terminal.options.theme = theme;
    }
  });

  watch(
    () => [props.projectId, props.open, terminalElement.value] as const,
    ([projectId, open, element], previous) => {
      if (previous && projectId !== previous[0]) {
        dispose();
      }
      observer?.disconnect();
      if (!open || !element) {
        cancelScheduledFit();
        terminal?.blur();
        if (!element) {
          terminalContainer?.remove();
        }
        return;
      }
      if (!terminal) {
        void connect();
        return;
      }
      if (terminalContainer) {
        element.append(terminalContainer);
      }
      observer?.observe(element);
      fit();
      if (status.value === 'connected') {
        terminal.focus();
      }
    },
    { immediate: true, flush: 'post' }
  );
  onBeforeUnmount(dispose);
</script>
