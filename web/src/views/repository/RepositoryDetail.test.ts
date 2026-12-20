// @vitest-environment happy-dom
import { createPinia, setActivePinia } from 'pinia';
import { createApp, h, nextTick, reactive, type FunctionalComponent, type SetupContext } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { repositoryApi } from '@/api/repository/repository';
import type { VariableResp } from '@/gen/proto/orbit/v1/common/common';
import type { RepositoryResp } from '@/gen/proto/orbit/v1/repository/repository';
import i18n from '@/i18n';
import { useProjectStore } from '@/stores/project';
import RepositoryDetail from './RepositoryDetail.vue';

const { routerPush, routeState, toastSuccess, toastError } = vi.hoisted(() => ({
  routerPush: vi.fn(),
  routeState: {
    params: { id: 'repo-1' } as Record<string, string>,
  },
  toastSuccess: vi.fn(),
  toastError: vi.fn(),
}));

const reactiveRoute = reactive(routeState);

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return {
    ...actual,
    useRoute: () => reactiveRoute,
    useRouter: () => ({
      push: routerPush,
    }),
  };
});

vi.mock('@/utils/request', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/utils/request')>();
  return {
    ...actual,
    default: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  };
});

vi.mock('@/api/repository/repository', () => ({
  repositoryApi: {
    get: vi.fn(),
    update: vi.fn(),
    delete: vi.fn(),
  },
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    success: toastSuccess,
    error: toastError,
  }),
}));

vi.mock('@/components/ui/AppDialog.vue', () => ({
  default: (props: { open?: boolean; title?: string }, { slots }: SetupContext) =>
    props.open
      ? h('div', { 'data-dialog': props.title }, [slots.default?.(), slots.footer?.()])
      : null,
}));

vi.mock('@/components/ui/SelectControl.vue', () => ({
  default: (props: { id?: string; modelValue?: string }) =>
    h('select', { id: props.id, value: props.modelValue ?? '' }),
}));

vi.mock('@/components/repository/RepositoryCredentialSelect.vue', () => ({
  default: (props: {
    modelValue?: string;
    selectedLabel?: string;
    'selected-label'?: string;
    'onUpdate:modelValue'?: (value: string) => void;
  }) =>
    h('div', {
      'data-credential-select': 'true',
      'data-selected-label': props.selectedLabel ?? props['selected-label'] ?? '',
      onClick: () => props['onUpdate:modelValue']?.('cred-2'),
    }),
}));

vi.mock('@/components/pipeline/VariableDeclarationsTable.vue', () => ({
  default: (props: {
    variables?: VariableResp[];
    disabled?: boolean;
    onEdit?: (variable: VariableResp) => void;
  }) =>
    h('div', { 'data-var-table': 'true', 'data-disabled': String(Boolean(props.disabled)) }, [
      ...(props.variables ?? []).map((variable) =>
        h(
          'button',
          {
            type: 'button',
            'data-edit-var': variable.name,
            onClick: () => props.onEdit?.(variable),
          },
          variable.name
        )
      ),
    ]),
}));

const RouterLinkStub: FunctionalComponent = (_, { slots }) => h('a', slots.default?.());

function makeRepo(overrides: Partial<RepositoryResp> = {}): RepositoryResp {
  return {
    id: 'repo-1',
    name: 'Repo One',
    code: 'repo-one',
    repository_type: 'remote_git',
    repository_url: 'https://example.test/one.git',
    default_branch: 'master',
    has_credential: true,
    git_credential_id: 'cred-1',
    git_credential_name: 'Primary SSH',
    variables: [
      {
        name: 'DEPLOY_ENV',
        kind: 'custom',
        scope: 'global',
        editable: true,
        configuration: {
          name: 'DEPLOY_ENV',
          description: 'env',
          default: undefined,
          value: 'prod',
          secret: false,
          source: 'repository_custom',
          editable: true,
          stage_id: '',
        },
      } as VariableResp,
    ],
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    ...overrides,
  };
}

async function flush() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await nextTick();
}

function mountDetail(activeProjectId: string | null = 'proj-1') {
  const pinia = createPinia();
  setActivePinia(pinia);
  const projectStore = useProjectStore();
  if (activeProjectId) {
    projectStore.setActiveProject(activeProjectId);
  }
  const container = document.createElement('div');
  document.body.appendChild(container);
  const app = createApp(RepositoryDetail);
  app.use(pinia);
  app.use(i18n);
  app.component('RouterLink', RouterLinkStub);
  app.mount(container);
  return {
    container,
    projectStore,
    unmount() {
      app.unmount();
      container.remove();
    },
  };
}

describe('RepositoryDetail', () => {
  beforeEach(() => {
    localStorage.clear();
    reactiveRoute.params = { id: 'repo-1' };
    routerPush.mockReset();
    toastSuccess.mockReset();
    toastError.mockReset();
    vi.mocked(repositoryApi.get).mockReset();
    vi.mocked(repositoryApi.update).mockReset();
    vi.mocked(repositoryApi.delete).mockReset();
  });

  it('waits silently when activeProjectId is null and renders retryable error state on fetch failure', async () => {
    const view = mountDetail(null);
    await flush();

    expect(routerPush).not.toHaveBeenCalled();
    expect(repositoryApi.get).not.toHaveBeenCalled();

    vi.mocked(repositoryApi.get).mockRejectedValueOnce(new Error('Repo load failed'));
    view.projectStore.setActiveProject('proj-1');
    await flush();

    expect(routerPush).not.toHaveBeenCalled();
    expect(view.container.querySelector('[role="alert"]')?.textContent).toContain(
      'Repo load failed'
    );

    vi.mocked(repositoryApi.get).mockResolvedValueOnce(makeRepo());
    const retryBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('common.retry'))
    );
    retryBtn?.click();
    await flush();

    expect(view.container.textContent).toContain('Repo One');
    view.unmount();
  });

  it('closes dialogs and reloads reactively when route.params.id changes', async () => {
    vi.mocked(repositoryApi.get)
      .mockResolvedValueOnce(makeRepo({ id: 'repo-1', name: 'Repo One' }))
      .mockResolvedValueOnce(makeRepo({ id: 'repo-2', name: 'Repo Two' }));

    const view = mountDetail('proj-1');
    await flush();

    // Open Add Variable dialog
    const addVarBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('repository.variables.add'))
    );
    addVarBtn?.click();
    await nextTick();
    expect(
      view.container.querySelector(`[data-dialog="${i18n.global.t('repository.variables.add')}"]`)
    ).not.toBeNull();

    // Switch route.params.id -> dialog closes and repo-2 loads
    reactiveRoute.params = { id: 'repo-2' };
    await flush();

    expect(
      view.container.querySelector(`[data-dialog="${i18n.global.t('repository.variables.add')}"]`)
    ).toBeNull();
    expect(repositoryApi.get).toHaveBeenLastCalledWith('proj-1', 'repo-2');
    expect(view.container.textContent).toContain('Repo Two');
    view.unmount();
  });

  it('blocks builtin variable names, passes conditional selectedLabel, and deletes without delete_workspace', async () => {
    vi.mocked(repositoryApi.get).mockResolvedValueOnce(makeRepo());
    vi.mocked(repositoryApi.delete).mockResolvedValueOnce();

    const view = mountDetail('proj-1');
    await flush();

    // Open Add Variable dialog and try builtin variable name
    const addVarBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('repository.variables.add'))
    );
    addVarBtn?.click();
    await nextTick();

    const varNameInput = view.container.querySelector(
      '#add-repository-variable-name'
    ) as HTMLInputElement;
    varNameInput.value = 'repository_ref';
    varNameInput.dispatchEvent(new Event('input'));
    await nextTick();

    const addForm = view.container.querySelector('form') as HTMLFormElement;
    addForm.dispatchEvent(new Event('submit', { cancelable: true }));
    await nextTick();

    expect(view.container.querySelector('[role="alert"]')?.textContent).toContain(
      i18n.global.t('repository.variables.nameBuiltin')
    );
    expect(repositoryApi.update).not.toHaveBeenCalled();

    // Open Edit dialog -> selectedLabel starts as 'Primary SSH', clears when credential switches to 'cred-2'
    const editBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('common.edit'))
    );
    editBtn?.click();
    await nextTick();

    const credSelect = view.container.querySelector('[data-credential-select]') as HTMLElement;
    expect(credSelect.getAttribute('data-selected-label')).toBe('Primary SSH');
    credSelect.click();
    await nextTick();
    expect(credSelect.getAttribute('data-selected-label')).toBe('');

    // Open Delete dialog -> no checkbox, calls repositoryApi.delete(projectId, repoId)
    const deleteBtn = Array.from(view.container.querySelectorAll('button')).find((button) =>
      button.textContent?.includes(i18n.global.t('common.delete'))
    );
    deleteBtn?.click();
    await nextTick();

    const deleteTitle = i18n.global.t('repository.delete');
    const deleteDialog = view.container.querySelector(`[data-dialog="${deleteTitle}"]`);
    expect(deleteDialog?.querySelector('input[type="checkbox"]')).toBeNull();
    const confirmBtn = Array.from(deleteDialog?.querySelectorAll('button') ?? []).find((button) =>
      button.textContent?.includes(i18n.global.t('common.confirm'))
    );
    confirmBtn?.click();
    await flush();

    expect(repositoryApi.delete).toHaveBeenCalledWith('proj-1', 'repo-1');
    expect(routerPush).toHaveBeenCalledWith('/p/proj-1/repository');
    view.unmount();
  });
});
