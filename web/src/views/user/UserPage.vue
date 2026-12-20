<template>
  <div class="space-y-6">
    <AppToolbar class="app-toolbar-simple" :aria-label="t('userManagement.toolbar')">
      <SearchControl
        v-model="searchText"
        class="shrink-0"
        :placeholder="t('userManagement.searchPlaceholder')"
        :loading="loadStatus === 'loading'"
        @search="handleSearch"
      />
      <div v-if="canWriteUsers" class="flex items-center gap-3">
        <button
          type="button"
          class="app-button-primary"
          :disabled="operating"
          @click="openCreateDialog"
        >
          <Plus class="size-4" />
          {{ t('userManagement.create') }}
        </button>
      </div>
    </AppToolbar>

    <div class="app-list-surface">
      <AppLoadingState v-if="loadStatus === 'loading'" />
      <div v-else-if="loadStatus === 'error'" class="space-y-3 py-16 text-center">
        <p class="text-sm text-destructive" role="alert">
          {{ loadError || t('userManagement.loadFailed') }}
        </p>
        <button type="button" class="app-button" @click="fetchUsers">
          {{ t('common.retry') }}
        </button>
      </div>
      <AppEmptyState v-else-if="users.length === 0" />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table min-w-[1080px]">
          <colgroup>
            <col class="w-[14%]" />
            <col class="w-[18%]" />
            <col class="w-[16%]" />
            <col class="w-[9%]" />
            <col class="w-[9%]" />
            <col class="w-[14%]" />
            <col class="w-[14%]" />
            <col v-if="canWriteUsers" class="w-[6%]" />
          </colgroup>
          <thead>
            <tr>
              <th>{{ t('userManagement.username') }}</th>
              <th>{{ t('userManagement.email') }}</th>
              <th>{{ t('userManagement.roles') }}</th>
              <th>{{ t('common.status') }}</th>
              <th>{{ t('userManagement.authSource') }}</th>
              <th>{{ t('common.createdAt') }}</th>
              <th>{{ t('userManagement.lastLoginAt') }}</th>
              <th v-if="canWriteUsers">{{ t('common.operation') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="user in users" :key="user.id">
              <td class="max-w-0 text-foreground">
                <AppTruncatedText :text="user.username" as-child>
                  <router-link
                    :to="{ name: 'UserDetail', params: { id: user.id } }"
                    class="app-link"
                  >
                    {{ user.username }}
                  </router-link>
                </AppTruncatedText>
              </td>
              <td class="max-w-0 text-foreground">
                <AppTruncatedText :text="user.email || '-'" />
              </td>
              <td class="max-w-0 text-foreground">
                <AppTruncatedText :text="formatRoleNames(user) || '-'" />
              </td>
              <td>
                <AppBadge
                  variant="status"
                  :tone="user.status === 'enabled' ? 'success' : 'default'"
                >
                  {{ t(userStatusLabelKey(user.status)) }}
                </AppBadge>
              </td>
              <td>
                <AppBadge variant="pill">{{ user.auth_source }}</AppBadge>
              </td>
              <td class="whitespace-nowrap text-foreground">
                <AppTableTime :time="user.created_at" />
              </td>
              <td class="whitespace-nowrap text-foreground">
                <AppTableTime :time="user.last_login_at" />
              </td>
              <td v-if="canWriteUsers" class="app-table-actions whitespace-nowrap">
                <div class="flex items-center gap-3">
                  <button
                    type="button"
                    class="app-link"
                    :disabled="operating"
                    @click="openEditDialog(user)"
                  >
                    {{ t('common.edit') }}
                  </button>
                  <button
                    v-if="user.status === 'enabled'"
                    type="button"
                    class="app-link-danger"
                    :disabled="operating"
                    @click="openDisableDialog(user)"
                  >
                    {{ t('userManagement.disable') }}
                  </button>
                  <button
                    v-else
                    type="button"
                    class="app-link"
                    :disabled="operating"
                    @click="handleEnable(user)"
                  >
                    {{ t('userManagement.enable') }}
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <ListPagination
        v-if="loadStatus === 'success' && users.length > 0"
        :current="pagination.current"
        :page-size="pagination.pageSize"
        :total="pagination.total"
        :total-pages="totalPages"
        @change-page="goPage"
        @change-page-size="handlePageSizeChange"
      />
    </div>

    <UserFormDialog
      :open="isCreateDialogOpen"
      :busy="operating"
      :submit-error="createSubmitError"
      @update:open="handleCreateDialogOpenChange"
      @submit="handleCreateSave"
    />

    <UserFormDialog
      :open="isEditDialogOpen"
      :user="editingUser"
      :busy="operating"
      :submit-error="editSubmitError"
      @update:open="handleEditDialogOpenChange"
      @submit="handleEditSave"
    />

    <UserConfirmDialog
      :open="isDisableDialogOpen"
      mode="disable"
      :username="disablingUser?.username"
      :busy="operating"
      :submit-error="disableSubmitError"
      @update:open="handleDisableDialogOpenChange"
      @confirm="handleDisableConfirm"
    />
  </div>
</template>

<script setup lang="ts">
  import { Plus } from '@lucide/vue';
  import { computed, onMounted, onUnmounted, reactive, ref } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import AppToolbar from '@/components/ui/AppToolbar.vue';
  import { userApi } from '@/api/user/user';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import { useAbortableRequest } from '@/composables/useAbortableRequest';
  import { useToast } from '@/composables/useToast';
  import { PERMISSIONS } from '@/constants/permissions';
  import type { UserListResp, UserResp } from '@/gen/proto/orbit/v1/user/user';
  import { useAuthStore } from '@/stores/auth';
  import UserConfirmDialog from './components/UserConfirmDialog.vue';
  import UserFormDialog, { type UserFormSubmitPayload } from './components/UserFormDialog.vue';
  import { isAbortError } from '@/utils/api-error';
  import { userStatusLabelKey } from './userForm';

  const { t } = useI18n();
  const router = useRouter();
  const toast = useToast();
  const authStore = useAuthStore();
  const { loading: operating, execute: executeOp } = useAbortableRequest();

  let active = true;
  let fetchSeq = 0;
  let listAbort: AbortController | undefined;
  let opAbort: AbortController | undefined;

  onUnmounted(() => {
    active = false;
    fetchSeq += 1;
    listAbort?.abort();
    opAbort?.abort();
  });

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const loadError = ref('');
  const users = ref<UserListResp[]>([]);
  const searchText = ref('');
  const appliedSearch = ref('');
  const pagination = reactive({ current: 1, pageSize: 10, total: 0 });

  const isCreateDialogOpen = ref(false);
  const createSubmitError = ref('');

  const isEditDialogOpen = ref(false);
  const editingUser = ref<UserListResp | null>(null);
  const editSubmitError = ref('');

  const isDisableDialogOpen = ref(false);
  const disablingUser = ref<UserListResp | null>(null);
  const disableSubmitError = ref('');

  const canWriteUsers = computed(() => authStore.hasPermission(PERMISSIONS.USER_WRITE));
  const totalPages = computed(() => Math.max(1, Math.ceil(pagination.total / pagination.pageSize)));

  function formatRoleNames(user: UserListResp): string {
    return user.role_items.map((role) => role.name).join(', ');
  }

  function updateUserStatus(userId: string, status: string) {
    users.value = users.value.map((user) => (user.id === userId ? { ...user, status } : user));
  }

  function updateUserSummary(updated: UserResp) {
    users.value = users.value.map((user) =>
      user.id === updated.id
        ? {
            ...user,
            username: updated.username,
            email: updated.email,
            status: updated.status,
            auth_source: updated.auth_source,
            updated_at: updated.updated_at,
            role_items: updated.role_items,
          }
        : user
    );
  }

  async function refreshCurrentUserSilently() {
    try {
      await authStore.fetchUser();
    } catch {
      // Updating the target user already succeeded; do not turn profile refresh failure into a save error.
    }
  }

  async function fetchUsers() {
    listAbort?.abort();
    const controller = new AbortController();
    listAbort = controller;
    const seq = ++fetchSeq;
    loadStatus.value = 'loading';
    loadError.value = '';
    try {
      const res = await userApi.list(
        {
          page: pagination.current,
          per_page: pagination.pageSize,
          search: appliedSearch.value || undefined,
        },
        controller.signal
      );
      if (!active || seq !== fetchSeq) {
        return;
      }
      users.value = res.items;
      pagination.total = res.total;
      loadStatus.value = 'success';
    } catch (error: unknown) {
      if (!active || seq !== fetchSeq || isAbortError(error)) {
        return;
      }
      loadError.value = error instanceof Error ? error.message : t('userManagement.loadFailed');
      loadStatus.value = 'error';
    } finally {
      if (listAbort === controller) {
        listAbort = undefined;
      }
    }
  }

  function handleSearch() {
    appliedSearch.value = searchText.value.trim();
    pagination.current = 1;
    void fetchUsers();
  }

  function goPage(page: number) {
    if (page < 1 || page > totalPages.value || page === pagination.current) {
      return;
    }
    pagination.current = page;
    void fetchUsers();
  }

  function handlePageSizeChange(pageSize: number) {
    pagination.pageSize = pageSize;
    pagination.current = 1;
    void fetchUsers();
  }

  function openCreateDialog() {
    if (operating.value) {
      return;
    }
    createSubmitError.value = '';
    isCreateDialogOpen.value = true;
  }

  function handleCreateDialogOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    isCreateDialogOpen.value = open;
    if (!open) {
      createSubmitError.value = '';
    }
  }

  function openEditDialog(user: UserListResp) {
    if (operating.value) {
      return;
    }
    editingUser.value = user;
    editSubmitError.value = '';
    isEditDialogOpen.value = true;
  }

  function handleEditDialogOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    isEditDialogOpen.value = open;
    if (!open) {
      editingUser.value = null;
      editSubmitError.value = '';
    }
  }

  function openDisableDialog(user: UserListResp) {
    if (operating.value) {
      return;
    }
    disablingUser.value = user;
    disableSubmitError.value = '';
    isDisableDialogOpen.value = true;
  }

  function handleDisableDialogOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    isDisableDialogOpen.value = open;
    if (!open) {
      disablingUser.value = null;
      disableSubmitError.value = '';
    }
  }

  async function handleCreateSave(payload: UserFormSubmitPayload) {
    if (operating.value) {
      return;
    }
    createSubmitError.value = '';
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    try {
      await executeOp(async () => {
        const created = await userApi.create(
          {
            username: payload.username,
            email: payload.email,
            password: payload.password ?? '',
          },
          controller.signal
        );
        if (!active) {
          return;
        }
        toast.success(t('userManagement.created'));
        isCreateDialogOpen.value = false;
        await router.push({ name: 'UserDetail', params: { id: created.id } });
      });
    } catch (error: unknown) {
      if (!active || isAbortError(error)) {
        return;
      }
      createSubmitError.value =
        error instanceof Error ? error.message : t('userManagement.saveFailed');
    } finally {
      if (opAbort === controller) {
        opAbort = undefined;
      }
    }
  }

  async function handleEditSave(payload: UserFormSubmitPayload) {
    const user = editingUser.value;
    if (operating.value || !user) {
      return;
    }
    editSubmitError.value = '';
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    const targetId = user.id;
    try {
      await executeOp(async () => {
        const updated = await userApi.update(
          targetId,
          {
            username: payload.username,
            email: payload.email,
            password: payload.password,
            status: payload.status,
          },
          controller.signal
        );
        if (!active) {
          return;
        }
        updateUserSummary(updated);
        if (targetId === authStore.user?.id) {
          await refreshCurrentUserSilently();
        }
        if (!active) {
          return;
        }
        toast.success(t('userManagement.updated'));
        isEditDialogOpen.value = false;
        editingUser.value = null;
      });
    } catch (error: unknown) {
      if (!active || isAbortError(error)) {
        return;
      }
      editSubmitError.value =
        error instanceof Error ? error.message : t('userManagement.saveFailed');
    } finally {
      if (opAbort === controller) {
        opAbort = undefined;
      }
    }
  }

  async function handleEnable(user: UserListResp) {
    if (operating.value) {
      return;
    }
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    const targetId = user.id;
    try {
      await executeOp(async () => {
        await userApi.enable(targetId, {}, controller.signal);
        if (!active) {
          return;
        }
        updateUserStatus(targetId, 'enabled');
        toast.success(t('userManagement.enabledToast'));
      });
    } catch (error: unknown) {
      if (!active || isAbortError(error)) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('userManagement.enableFailed'));
    } finally {
      if (opAbort === controller) {
        opAbort = undefined;
      }
    }
  }

  async function handleDisableConfirm() {
    const target = disablingUser.value;
    if (operating.value || !target) {
      return;
    }
    disableSubmitError.value = '';
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    const targetId = target.id;
    try {
      await executeOp(async () => {
        await userApi.disable(targetId, {}, controller.signal);
        if (!active) {
          return;
        }
        updateUserStatus(targetId, 'disabled');
        toast.success(t('userManagement.disabledToast'));
        isDisableDialogOpen.value = false;
        disablingUser.value = null;
      });
    } catch (error: unknown) {
      if (!active || isAbortError(error)) {
        return;
      }
      disableSubmitError.value =
        error instanceof Error ? error.message : t('userManagement.disableFailed');
    } finally {
      if (opAbort === controller) {
        opAbort = undefined;
      }
    }
  }

  onMounted(() => {
    void fetchUsers();
  });
</script>
