// @vitest-environment happy-dom
import { createApp, h, nextTick, type SetupContext } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';
import SshInitializationCommandDialog from './SshInitializationCommandDialog.vue';

const { toastSuccess, toastError } = vi.hoisted(() => ({
  toastSuccess: vi.fn(),
  toastError: vi.fn(),
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: toastSuccess,
    error: toastError,
  }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean; title?: string }, { slots }: SetupContext) =>
    props.open ? h('div', { 'data-dialog': 'ssh' }, [slots.default?.(), slots.footer?.()]) : null,
}));

function mountDialog(props: { open: boolean; command: string; loading?: boolean; error?: string }) {
  const container = document.createElement('div');
  document.body.appendChild(container);
  const app = createApp(SshInitializationCommandDialog, props);
  app.use(i18n);
  app.mount(container);
  return {
    container,
    unmount() {
      app.unmount();
      container.remove();
    },
  };
}

describe('SshInitializationCommandDialog', () => {
  beforeEach(() => {
    toastSuccess.mockReset();
    toastError.mockReset();
  });

  it('shows non-loading empty state text when command and error are empty', () => {
    const view = mountDialog({ open: true, command: '', loading: false, error: '' });
    expect(view.container.textContent).toContain(
      i18n.global.t('project.initialization.sshCommandEmpty')
    );
    const copyButton = view.container.querySelector('button') as HTMLButtonElement;
    expect(copyButton.disabled).toBe(true);
    view.unmount();
  });

  it('shows error alert without empty state text when error is present', () => {
    const view = mountDialog({ open: true, command: '', loading: false, error: 'SSH key failed' });
    expect(view.container.querySelector('[role="alert"]')?.textContent).toContain('SSH key failed');
    expect(view.container.textContent).not.toContain(
      i18n.global.t('project.initialization.sshCommandEmpty')
    );
    view.unmount();
  });

  it('renders command and copies it to clipboard', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });
    const view = mountDialog({ open: true, command: 'ssh-copy-id host', loading: false });
    const textarea = view.container.querySelector('textarea') as HTMLTextAreaElement;
    expect(textarea.value).toBe('ssh-copy-id host');

    const copyButton = view.container.querySelector('button') as HTMLButtonElement;
    copyButton.click();
    await nextTick();

    expect(writeText).toHaveBeenCalledWith('ssh-copy-id host');
    expect(toastSuccess).toHaveBeenCalledWith(
      i18n.global.t('project.initialization.sshCommandCopied')
    );
    view.unmount();
  });
});
