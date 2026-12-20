// @vitest-environment happy-dom
import { effectScope, nextTick, ref } from 'vue';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { useRemoteSelect } from './useRemoteSelect';

interface Item {
  id: string;
  name: string;
}

afterEach(() => {
  vi.useRealTimers();
});

async function flush() {
  await Promise.resolve();
  await Promise.resolve();
  await nextTick();
}

describe('useRemoteSelect', () => {
  it('loads items and debounces search while blocking search when disabled', async () => {
    vi.useFakeTimers();
    const projectId = ref<string | null>('proj-1');
    const modelValue = ref('');
    const disabled = ref(false);

    const fetchList = vi.fn(
      (_project: string, params: { page: number; per_page: number; search: string }) => {
        if (params.search === 'alpha') {
          return Promise.resolve({ items: [{ id: 'a1', name: 'Alpha' }], total: 1 });
        }
        return Promise.resolve({ items: [{ id: 'r1', name: 'First' }], total: 1 });
      }
    );
    const fetchById = vi.fn((_p: string, id: string) => Promise.resolve({ id, name: id }));

    const scope = effectScope();
    const state = scope.run(() =>
      useRemoteSelect<Item>({
        projectId,
        modelValue,
        disabled,
        debounceMs: 200,
        fallbackErrorMessage: () => 'load failed',
        fetchList,
        fetchById,
        toOption: (item) => ({ value: item.id, label: item.name }),
        onUpdateModelValue: (value) => {
          modelValue.value = value;
        },
      })
    );
    if (!state) {
      throw new Error('Failed to initialize useRemoteSelect scope');
    }

    await flush();
    expect(state.options.value).toEqual([{ value: 'r1', label: 'First' }]);

    state.search('alpha');
    await vi.advanceTimersByTimeAsync(199);
    expect(fetchList).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    await flush();
    expect(fetchList).toHaveBeenCalledTimes(2);
    expect(state.options.value).toEqual([{ value: 'a1', label: 'Alpha' }]);

    // Disabled guard blocks search
    disabled.value = true;
    state.search('beta');
    await vi.advanceTimersByTimeAsync(250);
    expect(fetchList).toHaveBeenCalledTimes(2);

    scope.stop();
  });

  it('falls back to fetchById when selected item is missing from the first page', async () => {
    const projectId = ref<string | null>('proj-1');
    const modelValue = ref('selected-off-page');

    const fetchList = vi.fn().mockResolvedValueOnce({
      items: [{ id: 'first-page', name: 'First Item' }],
      total: 101,
    });
    const fetchById = vi.fn().mockResolvedValueOnce({
      id: 'selected-off-page',
      name: 'Deploy Key',
    });

    const scope = effectScope();
    const state = scope.run(() =>
      useRemoteSelect<Item>({
        projectId,
        modelValue,
        fallbackErrorMessage: () => 'load failed',
        fetchList,
        fetchById,
        toOption: (item) => ({ value: item.id, label: item.name }),
        onUpdateModelValue: (value) => {
          modelValue.value = value;
        },
      })
    );
    if (!state) {
      throw new Error('Failed to initialize useRemoteSelect scope');
    }

    await flush();
    expect(fetchById).toHaveBeenCalledWith('proj-1', 'selected-off-page', expect.any(AbortSignal));
    expect(state.options.value).toEqual([
      { value: 'selected-off-page', label: 'Deploy Key' },
      { value: 'first-page', label: 'First Item' },
    ]);

    scope.stop();
  });

  it('clears selection on project switch without cross-project fetchById and clears loadError when projectId is null', async () => {
    const projectId = ref<string | null>('proj-1');
    const modelValue = ref('item-1');
    const emitted: string[] = [];

    const fetchList = vi
      .fn()
      .mockResolvedValueOnce({ items: [{ id: 'item-1', name: 'One' }], total: 1 })
      .mockRejectedValueOnce(new Error('list error'));
    const fetchById = vi.fn();

    const scope = effectScope();
    const state = scope.run(() =>
      useRemoteSelect<Item>({
        projectId,
        modelValue,
        fallbackErrorMessage: () => 'load failed',
        fetchList,
        fetchById,
        toOption: (item) => ({ value: item.id, label: item.name }),
        onUpdateModelValue: (value) => {
          emitted.push(value);
          modelValue.value = value;
        },
      })
    );
    if (!state) {
      throw new Error('Failed to initialize useRemoteSelect scope');
    }

    await flush();
    expect(state.options.value).toEqual([{ value: 'item-1', label: 'One' }]);

    fetchById.mockClear();
    projectId.value = 'proj-2';
    await flush();
    expect(emitted).toEqual(['']);
    expect(fetchById).not.toHaveBeenCalled();
    expect(state.loadError.value).toBe('list error');

    // AbortError must not overwrite loadError
    fetchList.mockRejectedValueOnce(Object.assign(new Error('aborted'), { name: 'AbortError' }));
    state.refresh();
    await flush();
    expect(state.loadError.value).toBe('');

    projectId.value = null;
    await flush();
    expect(state.loadError.value).toBe('');
    expect(state.options.value).toEqual([]);

    scope.stop();
  });
});
