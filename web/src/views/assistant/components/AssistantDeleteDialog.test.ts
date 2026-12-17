// @vitest-environment happy-dom
import { createApp, h, type SetupContext } from 'vue';
import { describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';
import AssistantDeleteDialog from './AssistantDeleteDialog.vue';

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (
    props: { open?: boolean; title?: string; 'onUpdate:open'?: (open: boolean) => void },
    { slots }: SetupContext
  ) =>
    props.open
      ? h('div', { 'data-dialog': 'delete' }, [
          h(
            'button',
            {
              type: 'button',
              'data-backdrop-close': 'true',
              onClick: () => props['onUpdate:open']?.(false),
            },
            'close'
          ),
          slots.default?.(),
          slots.footer?.(),
        ])
      : null,
}));

describe('AssistantDeleteDialog', () => {
  it('shows conversation title and inline submit error and blocks close while busy', () => {
    const onUpdateOpen = vi.fn();
    const container = document.createElement('div');
    document.body.appendChild(container);
    const app = createApp({
      render: () =>
        h(AssistantDeleteDialog, {
          open: true,
          conversationTitle: 'Investigate Prod Deploy',
          busy: true,
          submitError: 'Delete failed on server',
          'onUpdate:open': onUpdateOpen,
        }),
    });
    app.use(i18n);
    app.mount(container);

    expect(container.textContent).toContain('Investigate Prod Deploy');
    expect(container.querySelector('[role="alert"]')?.textContent).toContain(
      'Delete failed on server'
    );

    (container.querySelector('[data-backdrop-close]') as HTMLButtonElement).click();
    expect(onUpdateOpen).not.toHaveBeenCalled();

    app.unmount();
    container.remove();
  });
});
