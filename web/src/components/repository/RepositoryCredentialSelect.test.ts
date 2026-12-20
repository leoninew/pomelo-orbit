// @vitest-environment happy-dom
import { createApp, h, nextTick, reactive } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { credentialApi } from '@/api/credential/credential';
import RepositoryCredentialSelect from '@/components/repository/RepositoryCredentialSelect.vue';
import type { ComboboxOption } from '@/components/ui/ComboboxSelect.vue';
import type {
  CredentialDetailResp,
  CredentialResp,
} from '@/gen/proto/orbit/v1/credential/credential';
import i18n from '@/i18n';

vi.mock('@/api/credential/credential', () => ({
  credentialApi: { list: vi.fn(), get: vi.fn() },
}));

vi.mock('@/components/ui/ComboboxSelect.vue', () => ({
  default: (props: {
    options?: ComboboxOption[];
    disabled?: boolean;
    emptyText?: string;
    'empty-text'?: string;
  }) =>
    h(
      'div',
      {
        'data-disabled': String(Boolean(props.disabled)),
        'data-empty-text': props.emptyText ?? props['empty-text'] ?? '',
      },
      (props.options ?? [])
        .map((option) => `${option.label}${option.description ? `(${option.description})` : ''}`)
        .join(',')
    ),
}));

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

function mountSelect(initial: {
  modelValue: string;
  projectId: string | null;
  selectedLabel?: string;
  disabled?: boolean;
}) {
  const state = reactive({ ...initial });
  const container = document.createElement('div');
  document.body.append(container);
  const app = createApp({
    render: () =>
      h(RepositoryCredentialSelect, {
        modelValue: state.modelValue,
        projectId: state.projectId,
        selectedLabel: state.selectedLabel,
        disabled: state.disabled,
        'onUpdate:modelValue': (value: string) => {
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

describe('RepositoryCredentialSelect', () => {
  beforeEach(() => {
    vi.mocked(credentialApi.list).mockReset();
    vi.mocked(credentialApi.get).mockReset();
  });

  it('falls back to credentialApi.get when selected credential is not in first page and syncs rows', async () => {
    vi.mocked(credentialApi.list).mockResolvedValueOnce({
      items: [{ id: 'c-first', name: 'First Key', type: 'git', subtype: 'ssh' } as CredentialResp],
      total: 101,
      page: 1,
      per_page: 100,
      pages: 2,
    });
    vi.mocked(credentialApi.get).mockResolvedValueOnce({
      id: 'c-selected',
      name: 'Deploy Key',
      type: 'git',
      subtype: 'ssh',
    } as CredentialDetailResp);

    const view = mountSelect({
      modelValue: 'c-selected',
      projectId: 'proj-1',
      disabled: true,
    });
    await flush();

    expect(credentialApi.get).toHaveBeenCalledWith('proj-1', 'c-selected', expect.any(AbortSignal));
    expect(view.container.textContent).toContain('Deploy Key');
    expect(view.container.textContent).toContain('First Key');
    expect(view.container.firstElementChild?.getAttribute('data-disabled')).toBe('true');
    view.unmount();
  });

  it('prevents cross-project get on project switch and clears loadError when projectId becomes null', async () => {
    vi.mocked(credentialApi.list)
      .mockResolvedValueOnce({
        items: [{ id: 'c1', name: 'Cred One', type: 'git', subtype: 'https' } as CredentialResp],
        total: 1,
        page: 1,
        per_page: 100,
        pages: 1,
      })
      .mockRejectedValueOnce(new Error('Credential load failed'));

    const view = mountSelect({ modelValue: 'c1', projectId: 'proj-1' });
    await flush();

    vi.mocked(credentialApi.get).mockClear();
    view.state.projectId = 'proj-2';
    await flush();

    expect(credentialApi.get).not.toHaveBeenCalled();
    expect(view.state.modelValue).toBe('');
    expect(view.container.firstElementChild?.getAttribute('data-empty-text')).toBe(
      'Credential load failed'
    );

    view.state.projectId = null;
    await flush();
    expect(view.container.firstElementChild?.getAttribute('data-empty-text')).toBe(
      i18n.global.t('repository.noData')
    );
    view.unmount();
  });
});
