// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { RecordResp } from '@/gen/proto/orbit/v1/dns/dns';
import i18n from '@/i18n';
import DNSRecordFormDialog, { type DNSRecordFormSubmitPayload } from './DNSRecordFormDialog.vue';

const { dialogProps, actionsProps } = vi.hoisted(() => ({
  dialogProps: { current: {} as Record<string, unknown> },
  actionsProps: { current: {} as Record<string, unknown> },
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
    actionsProps.current = { ...props, ...attrs };
    const onConfirm = attrs.onConfirm as (() => void) | undefined;
    return h(
      'button',
      {
        type: 'button',
        'data-testid': 'confirm',
        disabled: Boolean(props.busy),
        onClick: () => onConfirm?.(),
      },
      String(props['confirm-label'] ?? '')
    );
  },
}));

vi.mock('@/components/ui/AppInput.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onUpdate = attrs['onUpdate:modelValue'] as ((val: string) => void) | undefined;
    const onInput = attrs.onInput as ((event: Event) => void) | undefined;
    return h('input', {
      id: attrs.id,
      value: props.modelValue ?? attrs['model-value'],
      readonly: Boolean(attrs.readonly) || attrs.readonly === '',
      disabled: Boolean(props.disabled),
      'aria-invalid': attrs['aria-invalid'],
      'aria-describedby': attrs['aria-describedby'],
      onInput: (event: Event) => {
        onUpdate?.((event.target as HTMLInputElement).value);
        onInput?.(event);
      },
    });
  },
}));

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onUpdate = attrs['onUpdate:modelValue'] as ((val: string) => void) | undefined;
    return h('select', {
      id: attrs.id,
      value: props.modelValue ?? attrs['model-value'],
      disabled: Boolean(props.disabled),
      onChange: (event: Event) => onUpdate?.((event.target as HTMLSelectElement).value),
    });
  },
}));

const sampleRecord: RecordResp = {
  id: 'rec-1',
  name: 'api.example.com',
  type: 'A',
  content: '192.0.2.1',
  ttl: 300,
  proxied: true,
  proxiable: true,
};

describe('DNSRecordFormDialog', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    dialogProps.current = {};
    actionsProps.current = {};
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    unmount?.();
    unmount = undefined;
    container.remove();
  });

  function mountDialog(initial: {
    open: boolean;
    mode: 'create' | 'edit';
    record?: RecordResp | null;
    busy?: boolean;
  }) {
    const submitted: DNSRecordFormSubmitPayload[] = [];
    const state = reactive({ busy: false, ...initial });
    const app = createApp({
      render: () =>
        h(DNSRecordFormDialog, {
          open: state.open,
          mode: state.mode,
          record: state.record,
          busy: state.busy,
          'onUpdate:open': (value: boolean) => {
            state.open = value;
          },
          onSubmit: (payload: DNSRecordFormSubmitPayload) => {
            submitted.push(payload);
          },
        }),
    });
    app.use(i18n);
    app.mount(container);
    unmount = () => app.unmount();
    return { state, submitted };
  }

  it('supports Enter submit in create mode, validates required fields, and forces ttl=1 when proxied', async () => {
    const { submitted } = mountDialog({ open: true, mode: 'create' });
    await nextTick();

    expect(actionsProps.current['confirm-label']).toBe(i18n.global.t('common.create'));

    const form = container.querySelector('form') as HTMLFormElement;
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await nextTick();
    expect(submitted).toHaveLength(0);
    expect(container.querySelectorAll('[role="alert"]').length).toBeGreaterThanOrEqual(2);

    const inputs = Array.from(
      container.querySelectorAll('input[type="text"], input:not([type])')
    ) as HTMLInputElement[];
    inputs[0].value = '  api.example.com  ';
    inputs[0].dispatchEvent(new Event('input'));
    inputs[1].value = '  192.0.2.10  ';
    inputs[1].dispatchEvent(new Event('input'));
    inputs[2].value = '300';
    inputs[2].dispatchEvent(new Event('input'));

    const checkbox = container.querySelector('input[type="checkbox"]') as HTMLInputElement;
    checkbox.checked = true;
    checkbox.dispatchEvent(new Event('change'));
    await nextTick();

    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await nextTick();

    expect(submitted).toEqual([
      {
        mode: 'create',
        data: {
          name: 'api.example.com',
          type: 'A',
          content: '192.0.2.10',
          ttl: 1,
          proxied: true,
        },
      },
    ]);
  });

  it('renders readonly name and type in edit mode, preserves explicit false proxied, and blocks close while busy', async () => {
    const { state, submitted } = mountDialog({
      open: true,
      mode: 'edit',
      record: sampleRecord,
    });
    await nextTick();

    expect(actionsProps.current['confirm-label']).toBe(i18n.global.t('common.save'));
    const readonlyInputs = Array.from(container.querySelectorAll('input')).filter(
      (el) => el.readOnly
    );
    expect(readonlyInputs.map((el) => el.value)).toEqual(['A', 'api.example.com']);

    const checkbox = container.querySelector('input[type="checkbox"]') as HTMLInputElement;
    checkbox.checked = false;
    checkbox.dispatchEvent(new Event('change'));
    await nextTick();

    const form = container.querySelector('form') as HTMLFormElement;
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await nextTick();

    expect(submitted).toEqual([
      {
        mode: 'edit',
        recordId: 'rec-1',
        data: { content: '192.0.2.1', ttl: 300, proxied: false },
      },
    ]);

    state.busy = true;
    await nextTick();
    const onUpdateOpen = dialogProps.current['onUpdate:open'] as (open: boolean) => void;
    onUpdateOpen(false);
    await nextTick();
    expect(state.open).toBe(true);
  });
});
