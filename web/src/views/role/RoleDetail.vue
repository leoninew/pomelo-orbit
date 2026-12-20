<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="role?.name ?? t('roleManagement.detailTitle')" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="role && canWriteRoles"
          type="button"
          class="app-button-danger"
          :disabled="operating"
          @click="openDeleteModal"
        >
          <Trash2 class="size-4" aria-hidden="true" />
          {{ t('common.delete') }}
        </button>
        <button type="button" class="app-button" @click="goBack">
          <ArrowLeft class="size-4" aria-hidden="true" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <DetailInfoCard
      :title="t('roleManagement.basicInfo')"
      :loading="detailLoading"
      :editable="Boolean(!detailLoading && !detailError && canWriteRoles && role)"
      :disabled="operating"
      @edit="openEditModal"
    >
      <div v-if="detailError" class="flex flex-col items-center gap-3 py-10 text-center">
        <p class="text-sm text-destructive" role="alert">{{ detailError }}</p>
        <button type="button" class="app-button" :disabled="detailLoading" @click="fetchRole">
          {{ t('common.retry') }}
        </button>
      </div>
      <dl v-else-if="role" class="app-detail-info-grid">
        <div>
          <dt>{{ t('roleManagement.code') }}</dt>
          <dd class="break-all">{{ role.code }}</dd>
        </div>
        <div>
          <dt>{{ t('common.name') }}</dt>
          <dd class="break-words">{{ role.name }}</dd>
        </div>
        <div>
          <dt>{{ t('common.description') }}</dt>
          <dd class="break-words">{{ role.description || '-' }}</dd>
        </div>
        <div>
          <dt>{{ t('common.createdAt') }}</dt>
          <dd class="text-muted-foreground">{{ formatTime(role.created_at) }}</dd>
        </div>
        <div>
          <dt>{{ t('common.updatedAt') }}</dt>
          <dd class="text-muted-foreground">{{ formatTime(role.updated_at) }}</dd>
        </div>
      </dl>
    </DetailInfoCard>

    <RolePermissionsCard
      :role="role"
      :loading="detailLoading"
      :error="detailError"
      :editable="canWriteRoles"
      :disabled="operating"
      :permission-name="getPermissionName"
      @edit="openPermissionModal"
    />

    <RoleFormDialog
      :open="isEditModalOpen"
      :role="role"
      :busy="operating"
      :submit-error="editSubmitError"
      @update:open="handleEditDialogOpenChange"
      @submit="handleEditOk"
    />

    <RolePermissionsDialog
      :open="isPermissionModalOpen"
      :initial-codes="role?.permission_codes ?? []"
      :busy="operating"
      :submit-error="permissionSubmitError"
      @update:open="handlePermissionDialogOpenChange"
      @submit="handlePermissionOk"
      @loaded="handlePermissionsLoaded"
    />

    <RoleDeleteDialog
      :open="isDeleteModalOpen"
      :role-name="role?.name"
      :busy="operating"
      :submit-error="deleteSubmitError"
      @update:open="handleDeleteDialogOpenChange"
      @confirm="handleDelete"
    />
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, Trash2 } from '@lucide/vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { roleApi } from '@/api/role/role';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { useToast } from '@/composables/useToast';
  import { PERMISSIONS } from '@/constants/permissions';
  import type { PermissionResp, RoleResp } from '@/gen/proto/orbit/v1/role/role';
  import { useAuthStore } from '@/stores/auth';
  import { formatTime } from '@/utils/time';
  import RoleDeleteDialog from './components/RoleDeleteDialog.vue';
  import RoleFormDialog from './components/RoleFormDialog.vue';
  import RolePermissionsCard from './components/RolePermissionsCard.vue';
  import RolePermissionsDialog from './components/RolePermissionsDialog.vue';
  import { isAbortError } from '@/utils/api-error';
  import type { RoleFormValue } from './roleForm';

  const props = defineProps<{ id: string }>();
  const { t } = useI18n();
  const router = useRouter();
  const toast = useToast();
  const authStore = useAuthStore();

  const role = ref<RoleResp>();
  const permissions = ref<PermissionResp[]>([]);
  const detailLoading = ref(false);
  const detailError = ref('');
  const operating = ref(false);

  const isEditModalOpen = ref(false);
  const isPermissionModalOpen = ref(false);
  const isDeleteModalOpen = ref(false);
  const editSubmitError = ref('');
  const permissionSubmitError = ref('');
  const deleteSubmitError = ref('');

  const canWriteRoles = computed(() => authStore.hasPermission(PERMISSIONS.ROLE_WRITE));

  let active = true;
  let detailSeq = 0;
  let opSeq = 0;
  let detailAbort: AbortController | undefined;
  let opAbort: AbortController | undefined;

  onUnmounted(() => {
    active = false;
    detailSeq += 1;
    opSeq += 1;
    detailAbort?.abort();
    detailAbort = undefined;
    opAbort?.abort();
    opAbort = undefined;
  });

  function goBack() {
    void router.push('/roles');
  }

  function getPermissionName(code: string): string {
    const permission = permissions.value.find((p) => p.code === code);
    return permission ? `${permission.name} (${code})` : code;
  }

  function handlePermissionsLoaded(items: PermissionResp[]) {
    permissions.value = items;
  }

  async function refreshCurrentUserSilently() {
    try {
      await authStore.fetchUser();
    } catch {
      // Do not mask a completed role mutation or block navigation when refreshing user fails.
    }
  }

  async function fetchRole() {
    const targetId = props.id;
    const seq = ++detailSeq;
    detailAbort?.abort();
    const controller = new AbortController();
    detailAbort = controller;
    detailLoading.value = true;
    detailError.value = '';
    try {
      const item = await roleApi.get(targetId, controller.signal);
      if (!active || seq !== detailSeq || props.id !== targetId) {
        return;
      }
      role.value = item;
    } catch (error) {
      if (!active || seq !== detailSeq || props.id !== targetId || isAbortError(error)) {
        return;
      }
      role.value = undefined;
      detailError.value = error instanceof Error ? error.message : t('roleManagement.loadFailed');
    } finally {
      if (detailAbort === controller) {
        detailAbort = undefined;
      }
      if (active && seq === detailSeq) {
        detailLoading.value = false;
      }
    }
  }

  function openEditModal() {
    if (operating.value || !role.value) {
      return;
    }
    editSubmitError.value = '';
    isEditModalOpen.value = true;
  }

  function handleEditDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    isEditModalOpen.value = nextOpen;
    if (!nextOpen) {
      editSubmitError.value = '';
    }
  }

  async function handleEditOk(value: RoleFormValue) {
    const current = role.value;
    if (!current || operating.value) {
      return;
    }
    const targetId = props.id;
    const seq = ++opSeq;
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    operating.value = true;
    editSubmitError.value = '';
    try {
      const updated = await roleApi.update(
        targetId,
        {
          code: value.code,
          name: value.name,
          description: value.description,
          permission_codes: [...current.permission_codes],
        },
        controller.signal
      );
      if (!active || seq !== opSeq || props.id !== targetId) {
        return;
      }
      role.value = updated;
      await refreshCurrentUserSilently();
      if (!active || seq !== opSeq || props.id !== targetId) {
        return;
      }
      isEditModalOpen.value = false;
      editSubmitError.value = '';
      toast.success(t('roleManagement.updated'));
    } catch (error) {
      if (active && seq === opSeq && props.id === targetId && !isAbortError(error)) {
        editSubmitError.value =
          error instanceof Error ? error.message : t('roleManagement.saveFailed');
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

  function openPermissionModal() {
    if (operating.value || !role.value) {
      return;
    }
    permissionSubmitError.value = '';
    isPermissionModalOpen.value = true;
  }

  function handlePermissionDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    isPermissionModalOpen.value = nextOpen;
    if (!nextOpen) {
      permissionSubmitError.value = '';
    }
  }

  async function handlePermissionOk(codes: string[]) {
    const current = role.value;
    if (!current || operating.value) {
      return;
    }
    const targetId = props.id;
    const seq = ++opSeq;
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    operating.value = true;
    permissionSubmitError.value = '';
    try {
      const updated = await roleApi.update(
        targetId,
        {
          code: current.code,
          name: current.name,
          description: current.description,
          permission_codes: codes,
        },
        controller.signal
      );
      if (!active || seq !== opSeq || props.id !== targetId) {
        return;
      }
      role.value = updated;
      await refreshCurrentUserSilently();
      if (!active || seq !== opSeq || props.id !== targetId) {
        return;
      }
      isPermissionModalOpen.value = false;
      permissionSubmitError.value = '';
      toast.success(t('roleManagement.updated'));
    } catch (error) {
      if (active && seq === opSeq && props.id === targetId && !isAbortError(error)) {
        permissionSubmitError.value =
          error instanceof Error ? error.message : t('roleManagement.saveFailed');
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

  function openDeleteModal() {
    if (operating.value || !role.value) {
      return;
    }
    deleteSubmitError.value = '';
    isDeleteModalOpen.value = true;
  }

  function handleDeleteDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    isDeleteModalOpen.value = nextOpen;
    if (!nextOpen) {
      deleteSubmitError.value = '';
    }
  }

  async function handleDelete() {
    if (operating.value) {
      return;
    }
    const targetId = props.id;
    const seq = ++opSeq;
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    operating.value = true;
    deleteSubmitError.value = '';
    try {
      await roleApi.delete(targetId, controller.signal);
      if (!active || seq !== opSeq || props.id !== targetId) {
        return;
      }
      await refreshCurrentUserSilently();
      if (!active || seq !== opSeq || props.id !== targetId) {
        return;
      }
      isDeleteModalOpen.value = false;
      deleteSubmitError.value = '';
      toast.success(t('roleManagement.deleted'));
      await router.push('/roles');
    } catch (error) {
      if (active && seq === opSeq && props.id === targetId && !isAbortError(error)) {
        deleteSubmitError.value =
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

  watch(
    () => props.id,
    () => {
      opSeq += 1;
      opAbort?.abort();
      opAbort = undefined;
      operating.value = false;
      role.value = undefined;
      detailError.value = '';
      isEditModalOpen.value = false;
      isPermissionModalOpen.value = false;
      isDeleteModalOpen.value = false;
      editSubmitError.value = '';
      permissionSubmitError.value = '';
      deleteSubmitError.value = '';
      void fetchRole();
    },
    { immediate: true }
  );
</script>
