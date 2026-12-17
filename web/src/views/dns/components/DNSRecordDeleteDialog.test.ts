// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';
import DNSRecordDeleteDialog from './DNSRecordDeleteDialog.vue';

const { dialogProps } = vi.hoisted(() => ({
  dialogProps: { current: {} as Record<string, unknown> },
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: Record<string, unknown>, { attrs, slots }: SetupContext) => {
    dialogProps.current = { ...props, ...attrs };
    return props.open
      ? h('div', { 'data-testid': 'dialog' }, [slots.default?.(), slots.footer?.()])
      : null;
  },
}));

vi.mock('@/components/ui/AppDialogActions.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onConfirm = attrs.onConfirm as (() => void) | undefined;
    const onCancel = attrs.onCancel as (() => void) | undefined;
    return h('div', [
      h(
        'button',
        { type: 'button', 'data-testid': 'cancel', onClick: () => onCancel?.() },
        'cancel'
      ),
      h(
        'button',
        {
          type: 'button',
          'data-testid': 'confirm',
          disabled: Boolean(props.busy),
          onClick: () => onConfirm?.(),
        },
        String(props['confirm-label'] ?? 'delete')
      ),
    ]);
  },
}));

describe('DNSRecordDeleteDialog', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    dialogProps.current = {};
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    unmount?.();
    unmount = undefined;
    container.remove();
  });

  it('displays record name and alert error, blocks close while busy, and emits confirm', async () => {
    let confirmed = 0;
    const state = reactive({
      open: true,
      recordName: 'api.example.com',
      busy: false,
      submitError: 'delete failed',
    });
    const app = createApp({
      render: () =>
        h(DNSRecordDeleteDialog, {
          open: state.open,
          recordName: state.recordName,
          busy: state.busy,
          submitError: state.submitError,
          'onUpdate:open': (value: boolean) => {
            state.open = value;
          },
          onConfirm: () => {
            confirmed += 1;
          },
        }),
    });
    app.use(i18n);
    app.mount(container);
    unmount = () => app.unmount();

    await nextTick();
    expect(container.textContent).toContain('api.example.com');
    expect(container.querySelector('[role="alert"]')?.textContent).toContain('delete failed');

    (container.querySelector('[data-testid="confirm"]') as HTMLButtonElement).click();
    expect(confirmed).toBe(1);

    state.busy = true;
    await nextTick();
    const onUpdateOpen = dialogProps.current['onUpdate:open'] as (open: boolean) => void;
    onUpdateOpen(false);
    await nextTick();
    expect(state.open).toBe(true);
  });
});
