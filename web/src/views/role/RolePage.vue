<template>
  <div class="space-y-6">
    <div class="app-toolbar-simple" role="toolbar" :aria-label="t('roleManagement.toolbar')">
      <SearchControl
        v-model="searchText"
        class="shrink-0"
        :placeholder="t('roleManagement.searchPlaceholder')"
        :disabled="operating"
        :loading="listLoading"
        @search="handleSearch"
      />
      <div v-if="canWriteRoles" class="flex items-center gap-3">
        <button
          type="button"
          class="app-button-primary"
          :disabled="operating"
          @click="openCreateDialog"
        >
          <Plus class="size-4" aria-hidden="true" />
          {{ t('roleManagement.create') }}
        </button>
      </div>
    </div>

    <div class="app-list-surface">
      <AppLoadingState v-if="listLoading" />
      <div v-else-if="listError" class="flex flex-col items-center gap-3 py-16 text-center">
        <p class="text-sm text-destructive" role="alert">{{ listError }}</p>
        <button type="button" class="app-button" :disabled="listLoading" @click="fetchRoles">
          {{ t('common.retry') }}
        </button>
      </div>
      <AppEmptyState v-else-if="roles.length === 0" />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table table-fixed min-w-[760px]">
          <colgroup>
            <col class="w-[20%]" />
            <col class="w-[20%]" />
            <col :class="canWriteRoles ? 'w-[32%]' : 'w-[44%]'" />
            <col class="w-[16%]" />
            <col v-if="canWriteRoles" class="w-[12%]" />
          </colgroup>
          <thead>
            <tr>
              <th>{{ t('roleManagement.code') }}</th>
              <th>{{ t('common.name') }}</th>
              <th>{{ t('common.description') }}</th>
              <th>{{ t('common.createdAt') }}</th>
              <th v-if="canWriteRoles">{{ t('common.operation') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="role in roles" :key="role.id">
              <td class="max-w-0 text-foreground">
                <AppTruncatedText class="text-sm" :text="role.code" as-child>
                  <router-link
                    :to="{ name: 'RoleDetail', params: { id: role.id } }"
                    class="app-link"
                  >
                    {{ role.code }}
                  </router-link>
                </AppTruncatedText>
              </td>
              <td class="max-w-0">
                <AppTruncatedText :text="role.name" />
              </td>
              <td class="max-w-0 text-foreground">
                <AppTruncatedText :text="role.description || '-'" />
              </td>
              <td class="whitespace-nowrap text-foreground">
                <AppTableTime :time="role.created_at" />
              </td>
              <td v-if="canWriteRoles" class="app-table-actions whitespace-nowrap">
                <div class="flex items-center gap-3">
                  <button
                    type="button"
                    class="app-link"
                    :disabled="operating"
                    @click="openEditDialog(role)"
                  >
                    {{ t('common.edit') }}
                  </button>
                  <button
                    type="button"
                    class="app-link-danger"
                    :disabled="operating"
                    @click="openConfirmDialog(role)"
                  >
                    {{ t('common.delete') }}
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <ListPagination
        v-if="!listLoading && !listError && roles.length > 0"
        :current="pagination.current"
        :page-size="pagination.pageSize"
        :total="pagination.total"
        :total-pages="totalPages"
        @change-page="goPage"
        @change-page-size="handlePageSizeChange"
      />
    </div>

    <RoleFormDialog
      :open="isDialogOpen"
      :role="editingRole"
      :busy="operating"
      :submit-error="submitError"
      @update:open="handleFormDialogOpenChange"
      @submit="handleSave"
    />

    <RoleDeleteDialog
      :open="Boolean(pendingDelete)"
      :role-name="pendingDelete?.name"
      :busy="operating"
      :submit-error="confirmSubmitError"
      @update:open="handleDeleteDialogOpenChange"
      @confirm="handleConfirm"
    />
  </div>
</template>

<script setup lang="ts">
  import { Plus } from '@lucide/vue';
  import { computed, onMounted, onUnmounted, reactive, ref } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { roleApi } from '@/api/role/role';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import { useToast } from '@/composables/useToast';
  import { PERMISSIONS } from '@/constants/permissions';
  import type { RoleResp } from '@/gen/proto/orbit/v1/role/role';
  import { useAuthStore } from '@/stores/auth';
  import RoleDeleteDialog from './components/RoleDeleteDialog.vue';
  import RoleFormDialog from './components/RoleFormDialog.vue';
  import { isAbortError } from '@/utils/api-error';
  import type { RoleFormValue } from './roleForm';

  const { t } = useI18n();
  const router = useRouter();
  const toast = useToast();
  const authStore = useAuthStore();

  const roles = ref<RoleResp[]>([]);
  const searchText = ref('');
  const appliedSearch = ref('');
  const listLoading = ref(false);
  const listError = ref('');
  const operating = ref(false);
  const pagination = reactive({ current: 1, pageSize: 10, total: 0 });

  const editingRole = ref<RoleResp | null>(null);
  const isDialogOpen = ref(false);
  const submitError = ref('');
  const pendingDelete = ref<RoleResp | null>(null);
  const confirmSubmitError = ref('');

  const canWriteRoles = computed(() => authStore.hasPermission(PERMISSIONS.ROLE_WRITE));
  const totalPages = computed(() => Math.max(1, Math.ceil(pagination.total / pagination.pageSize)));

  let active = true;
  let listSeq = 0;
  let opSeq = 0;
  let listAbort: AbortController | undefined;
  let opAbort: AbortController | undefined;

  onUnmounted(() => {
    active = false;
    listSeq += 1;
    opSeq += 1;
    listAbort?.abort();
    listAbort = undefined;
    opAbort?.abort();
    opAbort = undefined;
  });

  async function refreshCurrentUserSilently() {
    try {
      await authStore.fetchUser();
    } catch {
      // Do not mask a completed role mutation when refreshing current user permissions fails.
    }
  }

  async function fetchRoles() {
    const seq = ++listSeq;
    listAbort?.abort();
    const controller = new AbortController();
    listAbort = controller;
    listLoading.value = true;
    listError.value = '';
    try {
      const res = await roleApi.list(
        {
          page: pagination.current,
          per_page: pagination.pageSize,
          search: appliedSearch.value || undefined,
        },
        controller.signal
      );
      if (!active || seq !== listSeq) {
        return;
      }
      roles.value = res.items;
      pagination.total = res.total;
    } catch (error) {
      if (!active || seq !== listSeq || isAbortError(error)) {
        return;
      }
      listError.value = error instanceof Error ? error.message : t('roleManagement.loadFailed');
    } finally {
      if (listAbort === controller) {
        listAbort = undefined;
      }
      if (active && seq === listSeq) {
        listLoading.value = false;
      }
    }
  }

  function handleSearch() {
    appliedSearch.value = searchText.value.trim();
    pagination.current = 1;
    void fetchRoles();
  }

  function goPage(page: number) {
    if (page < 1 || page > totalPages.value || page === pagination.current) {
      return;
    }
    pagination.current = page;
    void fetchRoles();
  }

  function handlePageSizeChange(pageSize: number) {
    if (pageSize === pagination.pageSize) {
      return;
    }
    pagination.pageSize = pageSize;
    pagination.current = 1;
    void fetchRoles();
  }

  function openCreateDialog() {
    if (operating.value) {
      return;
    }
    editingRole.value = null;
    submitError.value = '';
    isDialogOpen.value = true;
  }

  function openEditDialog(role: RoleResp) {
    if (operating.value) {
      return;
    }
    editingRole.value = role;
    submitError.value = '';
    isDialogOpen.value = true;
  }

  function handleFormDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    isDialogOpen.value = nextOpen;
    if (!nextOpen) {
      editingRole.value = null;
      submitError.value = '';
    }
  }

  function openConfirmDialog(role: RoleResp) {
    if (operating.value) {
      return;
    }
    pendingDelete.value = role;
    confirmSubmitError.value = '';
  }

  function handleDeleteDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && !operating.value) {
      pendingDelete.value = null;
      confirmSubmitError.value = '';
    }
  }

  async function handleSave(value: RoleFormValue) {
    if (operating.value) {
      return;
    }
    const target = editingRole.value;
    const seq = ++opSeq;
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    operating.value = true;
    submitError.value = '';
    try {
      const payload = {
        code: value.code,
        name: value.name,
        description: value.description,
        permission_codes: target?.permission_codes ?? [],
      };
      if (target) {
        const updated = await roleApi.update(target.id, payload, controller.signal);
        if (!active || seq !== opSeq) {
          return;
        }
        await refreshCurrentUserSilently();
        if (!active || seq !== opSeq) {
          return;
        }
        isDialogOpen.value = false;
        editingRole.value = null;
        submitError.value = '';
        toast.success(t('roleManagement.updated'));
        if (!appliedSearch.value && roles.value.some((item) => item.id === updated.id)) {
          roles.value = roles.value.map((item) => (item.id === updated.id ? updated : item));
        } else {
          void fetchRoles();
        }
      } else {
        const created = await roleApi.create(payload, controller.signal);
        if (!active || seq !== opSeq) {
          return;
        }
        isDialogOpen.value = false;
        submitError.value = '';
        toast.success(t('roleManagement.created'));
        await router.push({ name: 'RoleDetail', params: { id: created.id } });
      }
    } catch (error) {
      if (active && seq === opSeq && !isAbortError(error)) {
        submitError.value = error instanceof Error ? error.message : t('roleManagement.saveFailed');
      }
    } finally {
      if (opAbort === controller) {
        opAbort = undefined;
      }
      if (active && seq === opSeq) {
        operating.value = false;
      }
    }
  }

  async function handleConfirm() {
    const target = pendingDelete.value;
    if (!target || operating.value) {
      return;
    }
    const seq = ++opSeq;
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    operating.value = true;
    confirmSubmitError.value = '';
    try {
      await roleApi.delete(target.id, controller.signal);
      if (!active || seq !== opSeq || pendingDelete.value?.id !== target.id) {
        return;
      }
      await refreshCurrentUserSilently();
      if (!active || seq !== opSeq) {
        return;
      }
      pendingDelete.value = null;
      confirmSubmitError.value = '';
      toast.success(t('roleManagement.deleted'));
      if (roles.value.length === 1 && pagination.current > 1) {
        pagination.current -= 1;
      }
      void fetchRoles();
    } catch (error) {
      if (
        active &&
        seq === opSeq &&
        pendingDelete.value?.id === target.id &&
        !isAbortError(error)
      ) {
        confirmSubmitError.value =
          error instanceof Error ? error.message : t('roleManagement.deleteFailed');
      }
    } finally {
      if (opAbort === controller) {
        opAbort = undefined;
      }
      if (active && seq === opSeq) {
        operating.value = false;
      }
    }
  }

  onMounted(() => {
    void fetchRoles();
  });
</script>
