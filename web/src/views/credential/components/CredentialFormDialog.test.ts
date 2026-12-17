// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type SetupContext } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { CredentialResp } from '@/gen/proto/orbit/v1/credential/credential';
import i18n from '@/i18n';
import CredentialFormDialog, { type CredentialFormSubmitPayload } from './CredentialFormDialog.vue';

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
        String(props['confirm-label'] ?? 'save')
      ),
    ]);
  },
}));

vi.mock('@/components/ui/AppInput.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onUpdate = attrs['onUpdate:modelValue'] as ((val: string) => void) | undefined;
    const onInput = attrs.onInput as ((event: Event) => void) | undefined;
    return h('input', {
      id: attrs.id,
      value: props.modelValue,
      disabled: Boolean(props.disabled),
      placeholder: attrs.placeholder,
      'aria-invalid': attrs['aria-invalid'],
      'aria-describedby': attrs['aria-describedby'],
      onInput: (event: Event) => {
        onUpdate?.((event.target as HTMLInputElement).value);
        onInput?.(event);
      },
    });
  },
}));

vi.mock('@/components/ui/AppTextarea.vue', () => ({
  default: (props: Record<string, unknown>, { attrs }: SetupContext) => {
    const onUpdate = attrs['onUpdate:modelValue'] as ((val: string) => void) | undefined;
    const onInput = attrs.onInput as ((event: Event) => void) | undefined;
    return h('textarea', {
      id: attrs.id,
      value: props.modelValue,
      disabled: Boolean(props.disabled),
      placeholder: attrs.placeholder,
      autocomplete: attrs.autocomplete,
      spellcheck: attrs.spellcheck,
      class: attrs.class,
      'aria-invalid': attrs['aria-invalid'],
      'aria-describedby': attrs['aria-describedby'],
      onInput: (event: Event) => {
        onUpdate?.((event.target as HTMLTextAreaElement).value);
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
      value: props.modelValue,
      disabled: Boolean(props.disabled),
      onChange: (event: Event) => onUpdate?.((event.target as HTMLSelectElement).value),
    });
  },
}));

const sampleCredential: CredentialResp = {
  id: 'cred-1',
  name: 'Prod Registry',
  type: 'registry',
  subtype: '',
  created_at: '2026-12-17T00:00:00Z',
  updated_at: '2026-12-17T00:00:00Z',
};

describe('CredentialFormDialog', () => {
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

  function mountDialog(initial: {
    open: boolean;
    mode: 'create' | 'edit';
    credential?: CredentialResp;
    busy?: boolean;
  }) {
    const submitted: CredentialFormSubmitPayload[] = [];
    const state = reactive({ busy: false, ...initial });
    const app = createApp({
      render: () =>
        h(CredentialFormDialog, {
          open: state.open,
          mode: state.mode,
          credential: state.credential,
          busy: state.busy,
          'onUpdate:open': (value: boolean) => {
            state.open = value;
          },
          onSubmit: (payload: CredentialFormSubmitPayload) => {
            submitted.push(payload);
          },
        }),
    });
    app.use(i18n);
    app.mount(container);
    unmount = () => app.unmount();
    return { state, submitted };
  }

  it('leaves secret empty in edit mode, omits data key when unchanged, and preserves secret whitespace when changed', async () => {
    const { submitted } = mountDialog({
      open: true,
      mode: 'edit',
      credential: sampleCredential,
    });
    await nextTick();

    const textarea = container.querySelector('textarea') as HTMLTextAreaElement;
    expect(textarea.value).toBe('');
    expect(textarea.placeholder).toBe(i18n.global.t('common.emptyKeepUnchanged'));
    expect(textarea.getAttribute('autocomplete')).toBe('off');
    expect(textarea.getAttribute('spellcheck')).toBe('false');
    expect(textarea.className).toContain('app-code-content');

    const nameInput = container.querySelector('input') as HTMLInputElement;
    nameInput.value = '  Renamed Registry  ';
    nameInput.dispatchEvent(new Event('input'));
    await nextTick();

    const form = container.querySelector('form') as HTMLFormElement;
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await nextTick();

    expect(submitted).toEqual([
      {
        mode: 'edit',
        id: 'cred-1',
        data: { name: 'Renamed Registry' },
      },
    ]);
    expect('data' in submitted[0].data).toBe(false);

    textarea.value = 'user:pass  ';
    textarea.dispatchEvent(new Event('input'));
    await nextTick();
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await nextTick();

    expect(submitted[1]).toEqual({
      mode: 'edit',
      id: 'cred-1',
      data: { name: 'Renamed Registry', data: 'user:pass  ' },
    });
  });

  it('clears secret textarea on close and blocks close while busy', async () => {
    const { state } = mountDialog({ open: true, mode: 'create' });
    await nextTick();

    const textarea = container.querySelector('textarea') as HTMLTextAreaElement;
    textarea.value = 'ghp_secret_value';
    textarea.dispatchEvent(new Event('input'));
    await nextTick();

    state.busy = true;
    await nextTick();
    const onUpdateOpen = dialogProps.current['onUpdate:open'] as (open: boolean) => void;
    onUpdateOpen(false);
    await nextTick();
    expect(state.open).toBe(true);

    state.busy = false;
    await nextTick();
    onUpdateOpen(false);
    await nextTick();
    expect(state.open).toBe(false);

    state.open = true;
    await nextTick();
    expect((container.querySelector('textarea') as HTMLTextAreaElement).value).toBe('');
  });

  it('links validation error via aria-describedby and role=alert in create mode', async () => {
    mountDialog({ open: true, mode: 'create' });
    await nextTick();

    const form = container.querySelector('form') as HTMLFormElement;
    form.dispatchEvent(new Event('submit', { cancelable: true }));
    await nextTick();

    const nameInput = container.querySelector('input') as HTMLInputElement;
    const errorId = nameInput.getAttribute('aria-describedby');
    expect(errorId).toBeTruthy();
    const errorEl = errorId ? container.querySelector(`#${CSS.escape(errorId)}`) : null;
    expect(errorEl?.getAttribute('role')).toBe('alert');
  });
});
