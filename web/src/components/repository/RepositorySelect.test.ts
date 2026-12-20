// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { repositoryApi } from '@/api/repository/repository';
import RepositorySelect from '@/components/repository/RepositorySelect.vue';
import type { ComboboxOption } from '@/components/ui/ComboboxSelect.vue';
import type { RepositoryResp } from '@/gen/proto/orbit/v1/repository/repository';
import i18n from '@/i18n';

vi.mock('@/api/repository/repository', () => ({
  repositoryApi: { list: vi.fn(), get: vi.fn() },
}));

vi.mock('@/components/ui/ComboboxSelect.vue', () => ({
  default: (props: {
    options?: ComboboxOption[];
    filterOptions?: boolean;
    'filter-options'?: boolean;
    disabled?: boolean;
    emptyText?: string;
    'empty-text'?: string;
    onSearch?: (value: string) => void;
  }) =>
    h(
      'div',
      {
        'data-filter-options': String(props.filterOptions ?? props['filter-options']),
        'data-disabled': String(Boolean(props.disabled)),
        'data-empty-text': props.emptyText ?? props['empty-text'] ?? '',
      },
      [
        h(
          'button',
          {
            type: 'button',
            'data-trigger-search': 'true',
            onClick: () => props.onSearch?.('foo'),
          },
          'search'
        ),
        h('span', { 'data-options': 'true' }, (props.options ?? []).map((o) => o.label).join(',')),
      ]
    ),
}));

const repository = (id: string, name: string, code = id) => ({ id, name, code }) as RepositoryResp;
const page = (items: RepositoryResp[], total: number) => ({
  items,
  total,
  page: 1,
  per_page: 100,
  pages: Math.ceil(total / 100),
});

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

function mountSelect(initial: {
  modelValue: string;
  projectId: string | null;
  disabled?: boolean;
  onUpdateModelValue?: (value: string) => void;
}) {
  const state = reactive({ ...initial });
  const container = document.createElement('div');
  document.body.append(container);
  const app = createApp({
    render: () =>
      h(RepositorySelect, {
        modelValue: state.modelValue,
        projectId: state.projectId,
        disabled: state.disabled,
        'onUpdate:modelValue': (value: string) => {
          state.onUpdateModelValue?.(value);
          state.modelValue = value;
        },
      }),
  });
  app.use(i18n);
  app.mount(container);
  return {
    container,
    state,
    unmount() {
      app.unmount();
      container.remove();
    },
  };
}

describe('RepositorySelect', () => {
  beforeEach(() => {
    vi.mocked(repositoryApi.list).mockReset();
    vi.mocked(repositoryApi.get).mockReset();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('keeps selected repository visible outside first page and does not let search cancel in-flight get', async () => {
    vi.useFakeTimers();
    let resolveSelected!: (value: RepositoryResp) => void;
    vi.mocked(repositoryApi.get).mockReturnValueOnce(
      new Promise<RepositoryResp>((resolve) => {
        resolveSelected = resolve;
      })
    );
    vi.mocked(repositoryApi.list)
      .mockResolvedValueOnce(page([repository('first', 'First Repo')], 101))
      .mockResolvedValueOnce(page([repository('foo', 'Foo Repo')], 1));

    const view = mountSelect({
      modelValue: 'selected',
      projectId: 'project-a',
    });
    await Promise.resolve();
    await nextTick();

    // Trigger search while get('selected') is still in flight
    (view.container.querySelector('[data-trigger-search]') as HTMLButtonElement).click();
    await vi.advanceTimersByTimeAsync(250);

    resolveSelected(repository('selected', 'Selected Repo'));
    await Promise.resolve();
    await Promise.resolve();
    await nextTick();

    const text = view.container.querySelector('[data-options]')?.textContent ?? '';
    expect(text).toContain('Selected Repo');
    expect(text).toContain('Foo Repo');
    const root = view.container.firstElementChild;
    expect(root?.getAttribute('data-filter-options')).toBe('false');
    expect(root?.getAttribute('data-disabled')).toBe('false');
    view.unmount();
  });

  it('forwards disabled state and blocks debounced search when disabled', async () => {
    vi.useFakeTimers();
    vi.mocked(repositoryApi.list).mockResolvedValueOnce(page([repository('first', 'First')], 1));

    const view = mountSelect({
      modelValue: '',
      projectId: 'project-a',
      disabled: true,
    });
    await Promise.resolve();
    await nextTick();

    expect(view.container.firstElementChild?.getAttribute('data-disabled')).toBe('true');
    (view.container.querySelector('[data-trigger-search]') as HTMLButtonElement).click();
    await vi.advanceTimersByTimeAsync(250);
    expect(repositoryApi.list).toHaveBeenCalledTimes(1);
    view.unmount();
  });

  it('discards stale get responses on rapid modelValue changes and avoids cross-project get on project switch', async () => {
    let resolveFirst!: (value: RepositoryResp) => void;
    let resolveSecond!: (value: RepositoryResp) => void;
    vi.mocked(repositoryApi.list).mockResolvedValue(page([], 0));
    vi.mocked(repositoryApi.get)
      .mockReturnValueOnce(new Promise<RepositoryResp>((resolve) => (resolveFirst = resolve)))
      .mockReturnValueOnce(new Promise<RepositoryResp>((resolve) => (resolveSecond = resolve)));

    const emitted: string[] = [];
    const view = mountSelect({
      modelValue: 'r1',
      projectId: 'project-a',
      onUpdateModelValue: (value) => emitted.push(value),
    });
    await nextTick();

    view.state.modelValue = 'r2';
    await nextTick();

    resolveSecond(repository('r2', 'Repo Two'));
    await flush();
    resolveFirst(repository('r1', 'Repo One'));
    await flush();

    expect(view.container.querySelector('[data-options]')?.textContent).toBe('Repo Two');

    // Switch project while modelValue is still 'r2': must clear modelValue without calling get('project-b', 'r2')
    vi.mocked(repositoryApi.get).mockClear();
    view.state.projectId = 'project-b';
    await flush();

    expect(emitted).toContain('');
    expect(repositoryApi.get).not.toHaveBeenCalled();

    // Clearing projectId clears loadError
    vi.mocked(repositoryApi.list).mockRejectedValueOnce(new Error('List boom'));
    view.state.projectId = 'project-c';
    await flush();
    expect(view.container.firstElementChild?.getAttribute('data-empty-text')).toBe('List boom');

    view.state.projectId = null;
    await flush();
    expect(view.container.firstElementChild?.getAttribute('data-empty-text')).toBe(
      i18n.global.t('repository.noData')
    );
    view.unmount();
  });
});
