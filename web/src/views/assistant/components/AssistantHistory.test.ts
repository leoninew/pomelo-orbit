// @vitest-environment happy-dom
import { createApp, h, nextTick, type SetupContext } from 'vue';
import { describe, expect, it, vi } from 'vitest';
import type { AssistantConversation } from '@/gen/proto/orbit/v1/assistant/assistant';
import i18n from '@/i18n';
import AssistantHistory from './AssistantHistory.vue';

vi.mock('@/components/ui/AppActionMenu.vue', () => ({
  default: (props: { onSelect?: (value: string) => void }, { slots }: SetupContext) =>
    h('div', { 'data-action-menu': 'true' }, [
      slots.trigger?.(),
      h(
        'button',
        { type: 'button', 'data-delete-action': 'true', onClick: () => props.onSelect?.('delete') },
        'delete'
      ),
    ]),
}));

vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }, { slots }: SetupContext) =>
    h('span', slots.default ? slots.default() : props.text),
}));

function makeConversation(id: string, title: string): AssistantConversation {
  return {
    id,
    project_id: 'proj-1',
    title,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  };
}

function mountHistory(props: {
  conversations: AssistantConversation[];
  activeConversationId?: string;
  loading?: boolean;
  error?: string;
  canWrite: boolean;
  onRetry?: () => void;
  onDelete?: (conversation: AssistantConversation) => void;
}) {
  const container = document.createElement('div');
  document.body.appendChild(container);
  const app = createApp({
    render: () =>
      h(AssistantHistory, {
        conversations: props.conversations,
        activeConversationId: props.activeConversationId,
        loading: props.loading ?? false,
        error: props.error ?? '',
        canWrite: props.canWrite,
        onRetry: props.onRetry,
        onDelete: props.onDelete,
      }),
  });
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

describe('AssistantHistory', () => {
  it('renders error alert with retry button instead of empty state on load error', async () => {
    const onRetry = vi.fn();
    const view = mountHistory({
      conversations: [],
      error: 'History API down',
      canWrite: true,
      onRetry,
    });

    expect(view.container.querySelector('[role="alert"]')?.textContent).toContain(
      'History API down'
    );
    expect(view.container.textContent).not.toContain(i18n.global.t('assistant.historyEmpty'));

    const retryBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('common.retry'))
    );
    retryBtn?.click();
    await nextTick();
    expect(onRetry).toHaveBeenCalledTimes(1);
    view.unmount();
  });

  it('hides new and delete actions when read-only and allows deleting non-active items when writable', () => {
    const items = [makeConversation('c1', 'Active Conv'), makeConversation('c2', 'Other Conv')];

    const readOnlyView = mountHistory({
      conversations: items,
      activeConversationId: 'c1',
      canWrite: false,
    });
    expect(
      readOnlyView.container.querySelector(
        `[aria-label="${i18n.global.t('assistant.newConversation')}"]`
      )
    ).toBeNull();
    expect(readOnlyView.container.querySelectorAll('[data-action-menu]').length).toBe(0);
    readOnlyView.unmount();

    const onDelete = vi.fn();
    const writableView = mountHistory({
      conversations: items,
      activeConversationId: 'c1',
      canWrite: true,
      onDelete,
    });
    const deleteTriggers = writableView.container.querySelectorAll('[data-delete-action]');
    expect(deleteTriggers.length).toBe(2);
    (deleteTriggers[1] as HTMLButtonElement).click();
    expect(onDelete).toHaveBeenCalledWith(items[1]);
    writableView.unmount();
  });
});
