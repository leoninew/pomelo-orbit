// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive, type App, type Slots } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type {
  PipelineStagePaginatedResp,
  PipelineStageResp,
} from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';
import i18n from '@/i18n';

const { listMock, deleteMock, toastErrorMock, projectStoreRef } = vi.hoisted(() => ({
  listMock: vi.fn(),
  deleteMock: vi.fn(),
  toastErrorMock: vi.fn(),
  projectStoreRef: {
    current: { activeProjectId: 'proj-a' as string | null },
  },
}));

vi.mock('vue-router', () => ({
  useRouter: () => ({
    push: vi.fn(),
  }),
}));

vi.mock('@/api/pipeline/pipeline_stage', () => ({
  pipelineStageApi: {
    list: listMock,
    create: vi.fn(),
    delete: deleteMock,
  },
}));

vi.mock('@/stores/project', () => ({
  useProjectStore: () => projectStoreRef.current,
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: vi.fn(),
    error: toastErrorMock,
  }),
}));

vi.mock('@/components/ui/SearchControl.vue', () => ({ default: () => null }));
vi.mock('@/components/ui/AppTruncatedText.vue', () => ({
  default: (props: { text?: string }) => h('span', props.text),
}));
vi.mock('@/components/ui/ListPagination.vue', () => ({
  default: (
    props: { current?: number },
    { emit }: { emit: (event: string, page: number) => void }
  ) =>
    h(
      'button',
      {
        type: 'button',
        'data-test': 'go-page-2',
        'data-current': String(props.current),
        onClick: () => emit('change-page', 2),
      },
      'page-2'
    ),
}));
vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean }, { slots }: { slots: Slots }) =>
    props.open ? h('div', { class: 'mock-dialog' }, [slots.default?.(), slots.footer?.()]) : null,
}));

import PipelineStagePage from './PipelineStagePage.vue';

const reactiveProjectStore = reactive<{ activeProjectId: string | null }>({
  activeProjectId: 'proj-a',
});
projectStoreRef.current = reactiveProjectStore;

let app: App | undefined;
let target: HTMLDivElement | undefined;

const sampleStage: PipelineStageResp = {
  id: 'stage-1',
  project_id: 'proj-a',
  kind: 'template',
  name: 'Build',
  image: 'golang:1.25',
  script: '',
  description: '',
  version: 1,
  created_at: '2026-12-16T00:00:00Z',
  updated_at: '2026-12-16T00:00:00Z',
  artifacts: [],
};

async function flushPromises() {
  for (let i = 0; i < 6; i += 1) {
    await Promise.resolve();
  }
  await nextTick();
}

function mountPage() {
  target = document.createElement('div');
  document.body.append(target);
  app = createApp({
    render: () => h(PipelineStagePage),
  }).use(i18n);
  app.component('RouterLink', (props: { to?: string }, { slots }: { slots: Slots }) =>
    h('a', { href: props.to }, slots.default?.())
  );
  app.mount(target);
  return target;
}

afterEach(() => {
  app?.unmount();
  target?.remove();
  app = undefined;
  target = undefined;
  reactiveProjectStore.activeProjectId = 'proj-a';
  vi.clearAllMocks();
});

describe('PipelineStagePage', () => {
  it('handles list load rejection gracefully and falls back to previous page when deleting last item', async () => {
    listMock
      .mockResolvedValueOnce({
        items: [sampleStage],
        total: 21,
        page: 1,
        per_page: 20,
        pages: 2,
      } satisfies PipelineStagePaginatedResp)
      .mockResolvedValueOnce({
        items: [sampleStage],
        total: 21,
        page: 2,
        per_page: 20,
        pages: 2,
      } satisfies PipelineStagePaginatedResp)
      .mockResolvedValueOnce({
        items: [sampleStage],
        total: 20,
        page: 1,
        per_page: 20,
        pages: 1,
      } satisfies PipelineStagePaginatedResp);
    deleteMock.mockResolvedValue(undefined);

    const root = mountPage();
    await flushPromises();

    root.querySelector<HTMLButtonElement>('[data-test="go-page-2"]')?.click();
    await flushPromises();
    expect(listMock).toHaveBeenLastCalledWith('proj-a', {
      search: undefined,
      page: 2,
      per_page: 20,
    });

    const deleteTrigger = Array.from(root.querySelectorAll('button')).find(
      (button) => button.textContent?.trim() === i18n.global.t('common.delete')
    );
    deleteTrigger?.click();
    await nextTick();

    const confirmButton = Array.from(
      root.querySelectorAll<HTMLButtonElement>('.mock-dialog button')
    ).find((button) => button.textContent?.trim() === i18n.global.t('common.delete'));
    confirmButton?.click();
    await flushPromises();

    expect(listMock).toHaveBeenLastCalledWith('proj-a', {
      search: undefined,
      page: 1,
      per_page: 20,
    });
  });

  it('shows error state without unhandled rejection when list fails', async () => {
    listMock.mockRejectedValue(new Error('network error'));

    const root = mountPage();
    await flushPromises();

    expect(root.textContent).toContain('network error');
    expect(toastErrorMock).toHaveBeenCalledWith('network error');
  });
});
