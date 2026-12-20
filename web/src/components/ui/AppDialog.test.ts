// @vitest-environment happy-dom
import { createApp, h, nextTick, ref, type App, type SetupContext } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import AppDialog from './AppDialog.vue';

vi.mock('reka-ui', () => ({
  DialogRoot: (props: Record<string, unknown>, { attrs, slots }: SetupContext) => {
    const open = Boolean(props.open ?? attrs.open);
    const onUpdateOpen = attrs['onUpdate:open'] as ((val: boolean) => void) | undefined;
    if (!open) {
      return null;
    }
    return h('div', { 'data-testid': 'dialog-root' }, [
      h(
        'button',
        {
          type: 'button',
          'data-testid': 'close-dialog',
          onClick: () => onUpdateOpen?.(false),
        },
        'close'
      ),
      slots.default?.(),
    ]);
  },
  DialogPortal: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('div', slots.default?.()),
  DialogOverlay: () => h('div', { 'data-testid': 'dialog-overlay' }),
  DialogContent: (_props: Record<string, unknown>, { attrs, slots }: SetupContext) => {
    const onEscapeKeyDown = attrs.onEscapeKeyDown as ((event: Event) => void) | undefined;
    const onPointerDownOutside = attrs.onPointerDownOutside as ((event: Event) => void) | undefined;
    const onInteractOutside = attrs.onInteractOutside as ((event: Event) => void) | undefined;
    return h('div', { role: 'dialog', ...attrs }, [
      h(
        'button',
        {
          type: 'button',
          'data-testid': 'trigger-dismiss',
          onClick: () => {
            const escapeEvent = new Event('keydown', { cancelable: true });
            const pointerEvent = new Event('pointerdown', { cancelable: true });
            const interactEvent = new Event('focusin', { cancelable: true });
            onEscapeKeyDown?.(escapeEvent);
            onPointerDownOutside?.(pointerEvent);
            onInteractOutside?.(interactEvent);
            if (!escapeEvent.defaultPrevented) {
              attrs['data-escape-prevented'] = 'false';
            }
            if (
              escapeEvent.defaultPrevented &&
              pointerEvent.defaultPrevented &&
              interactEvent.defaultPrevented
            ) {
              onDismissPrevented?.();
            }
          },
        },
        'dismiss'
      ),
      slots.default?.(),
    ]);
  },
  DialogTitle: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('h2', slots.default?.()),
  DialogDescription: (_props: Record<string, unknown>, { slots }: SetupContext) =>
    h('p', { 'data-testid': 'dialog-desc' }, slots.default?.()),
}));

let onDismissPrevented: (() => void) | undefined;
let app: App | undefined;
let target: HTMLDivElement | undefined;

async function mount(view: () => ReturnType<typeof h>) {
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({ render: view });
  app.mount(target);
  await nextTick();
  return target;
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  onDismissPrevented = undefined;
});

describe('AppDialog', () => {
  it('renders title, description, body, footer and emits update:open', async () => {
    const open = ref(true);
    const onUpdateOpen = vi.fn((next: boolean) => {
      open.value = next;
    });

    const root = await mount(() =>
      h(
        AppDialog,
        {
          open: open.value,
          title: 'Confirm Action',
          description: 'Proceed carefully.',
          'onUpdate:open': onUpdateOpen,
        },
        {
          default: () => h('div', { 'data-testid': 'body' }, 'Dialog body'),
          footer: () => h('div', { 'data-testid': 'footer' }, 'Footer actions'),
        }
      )
    );

    expect(root.querySelector('h2')?.textContent).toBe('Confirm Action');
    expect(root.querySelector('[data-testid="dialog-desc"]')?.textContent).toBe(
      'Proceed carefully.'
    );
    expect(root.querySelector('[data-testid="body"]')?.textContent).toBe('Dialog body');
    expect(root.querySelector('[data-testid="footer"]')?.textContent).toBe('Footer actions');

    root.querySelector<HTMLButtonElement>('[data-testid="close-dialog"]')?.click();
    await nextTick();
    expect(onUpdateOpen).toHaveBeenCalledWith(false);
    expect(root.querySelector('[role="dialog"]')).toBeNull();
  });

  it('blocks close requests and dismiss events when busy is true', async () => {
    const open = ref(true);
    const onUpdateOpen = vi.fn((next: boolean) => {
      open.value = next;
    });
    const preventedSpy = vi.fn();
    onDismissPrevented = preventedSpy;

    const root = await mount(() =>
      h(AppDialog, {
        open: open.value,
        title: 'Deleting',
        busy: true,
        'onUpdate:open': onUpdateOpen,
      })
    );

    root.querySelector<HTMLButtonElement>('[data-testid="close-dialog"]')?.click();
    root.querySelector<HTMLButtonElement>('[data-testid="trigger-dismiss"]')?.click();
    await nextTick();

    expect(onUpdateOpen).not.toHaveBeenCalled();
    expect(preventedSpy).toHaveBeenCalledTimes(1);
    expect(root.querySelector('[role="dialog"]')).not.toBeNull();
  });
});
