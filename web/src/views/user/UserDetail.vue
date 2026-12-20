<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="user?.username ?? t('userManagement.detailTitle')" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="user && canWriteUsers && user.status === 'enabled'"
          type="button"
          class="app-button-danger"
          :disabled="operating"
          @click="openDisableModal"
        >
          <Ban class="size-4" />
          {{ t('userManagement.disable') }}
        </button>
        <button
          v-if="user && canWriteUsers && user.status === 'disabled'"
          type="button"
          class="app-button"
          :disabled="operating"
          @click="handleEnable"
        >
          <CheckCircle class="size-4" />
          {{ t('userManagement.enable') }}
        </button>
        <button
          v-if="user && canWriteUsers"
          type="button"
          class="app-button-danger"
          :disabled="operating"
          @click="openDeleteModal"
        >
          <Trash2 class="size-4" />
          {{ t('common.delete') }}
        </button>
        <button type="button" class="app-button" @click="router.push('/users')">
          <ArrowLeft class="size-4" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <DetailInfoCard
      :title="t('userManagement.basicInfo')"
      :loading="loadStatus === 'loading'"
      :editable="Boolean(canWriteUsers && user && loadStatus !== 'error')"
      :disabled="operating"
      @edit="openEditModal"
    >
      <div v-if="loadStatus === 'error'" class="space-y-3 py-8 text-center">
        <p class="text-sm text-destructive" role="alert">
          {{ loadError || t('userManagement.loadFailed') }}
        </p>
        <button type="button" class="app-button" @click="fetchUser">
          {{ t('common.retry') }}
        </button>
      </div>
      <dl v-else-if="user" class="app-detail-info-grid">
        <div>
          <dt>{{ t('userManagement.username') }}</dt>
          <dd>{{ user.username }}</dd>
        </div>
        <div>
          <dt>{{ t('userManagement.email') }}</dt>
          <dd>{{ user.email }}</dd>
        </div>
        <div>
          <dt>{{ t('common.status') }}</dt>
          <dd>
            <AppBadge variant="status" :tone="user.status === 'enabled' ? 'success' : 'default'">
              {{ t(userStatusLabelKey(user.status)) }}
            </AppBadge>
          </dd>
        </div>
        <div>
          <dt>{{ t('userManagement.authSource') }}</dt>
          <dd>
            <AppBadge variant="pill">{{ user.auth_source }}</AppBadge>
          </dd>
        </div>
        <div>
          <dt>{{ t('common.createdAt') }}</dt>
          <dd class="text-muted-foreground">{{ formatTime(user.created_at) }}</dd>
        </div>
        <div>
          <dt>{{ t('userManagement.lastLoginAt') }}</dt>
          <dd class="text-muted-foreground">{{ formatTime(user.last_login_at) }}</dd>
        </div>
        <div>
          <dt>{{ t('common.updatedAt') }}</dt>
          <dd class="text-muted-foreground">{{ formatTime(user.updated_at) }}</dd>
        </div>
      </dl>
    </DetailInfoCard>

    <UserRolesCard
      :user="user"
      :loading="loadStatus === 'loading'"
      :error="loadStatus === 'error' ? loadError : ''"
      :editable="canAssignRoles"
      :disabled="operating"
      @edit="openRoleModal"
    />

    <UserFormDialog
      :open="isEditModalOpen"
      :user="user"
      :busy="operating"
      :submit-error="editSubmitError"
      @update:open="handleEditModalOpenChange"
      @submit="handleEditOk"
    />

    <UserRolesDialog
      :open="isRoleModalOpen"
      :initial-role-ids="currentRoleIds"
      :busy="operating"
      :submit-error="roleSubmitError"
      @update:open="handleRoleModalOpenChange"
      @submit="handleRoleOk"
    />

    <UserConfirmDialog
      :open="isDisableModalOpen"
      mode="disable"
      :username="user?.username"
      :busy="operating"
      :submit-error="disableSubmitError"
      @update:open="handleDisableModalOpenChange"
      @confirm="handleDisable"
    />

    <UserConfirmDialog
      :open="isDeleteModalOpen"
      mode="delete"
      :username="user?.username"
      :busy="operating"
      :submit-error="deleteSubmitError"
      @update:open="handleDeleteModalOpenChange"
      @confirm="handleDelete"
    />
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, Ban, CheckCircle, Trash2 } from '@lucide/vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { userApi } from '@/api/user/user';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { useAbortableRequest } from '@/composables/useAbortableRequest';
  import { useToast } from '@/composables/useToast';
  import { PERMISSIONS } from '@/constants/permissions';
  import type { UserResp } from '@/gen/proto/orbit/v1/user/user';
  import { useAuthStore } from '@/stores/auth';
  import { formatTime } from '@/utils/time';
  import UserConfirmDialog from './components/UserConfirmDialog.vue';
  import UserFormDialog, { type UserFormSubmitPayload } from './components/UserFormDialog.vue';
  import UserRolesCard from './components/UserRolesCard.vue';
  import UserRolesDialog from './components/UserRolesDialog.vue';
  import { isAbortError } from '@/utils/api-error';
  import { userStatusLabelKey } from './userForm';

  const props = defineProps<{ id: string }>();
  const { t } = useI18n();
  const router = useRouter();
  const toast = useToast();
  const authStore = useAuthStore();
  const { loading: operating, execute: executeOp } = useAbortableRequest();

  let active = true;
  let fetchSeq = 0;
  let detailAbort: AbortController | undefined;
  let opAbort: AbortController | undefined;

  onUnmounted(() => {
    active = false;
    fetchSeq += 1;
    detailAbort?.abort();
    opAbort?.abort();
  });

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const loadError = ref('');
  const user = ref<UserResp>();

  const isEditModalOpen = ref(false);
  const editSubmitError = ref('');
  const isRoleModalOpen = ref(false);
  const roleSubmitError = ref('');
  const isDisableModalOpen = ref(false);
  const disableSubmitError = ref('');
  const isDeleteModalOpen = ref(false);
  const deleteSubmitError = ref('');

  const canWriteUsers = computed(() => authStore.hasPermission(PERMISSIONS.USER_WRITE));
  const canAssignRoles = computed(
    () =>
      authStore.hasPermission(PERMISSIONS.USER_WRITE) &&
      authStore.hasPermission(PERMISSIONS.ROLE_READ) &&
      authStore.hasPermission(PERMISSIONS.ROLE_WRITE)
  );
  const currentRoleIds = computed(() => user.value?.role_items.map((role) => role.id) ?? []);

  function isCurrent(targetId: string): boolean {
    return active && props.id === targetId;
  }

  function resetState() {
    user.value = undefined;
    loadError.value = '';
    isEditModalOpen.value = false;
    editSubmitError.value = '';
    isRoleModalOpen.value = false;
    roleSubmitError.value = '';
    isDisableModalOpen.value = false;
    disableSubmitError.value = '';
    isDeleteModalOpen.value = false;
    deleteSubmitError.value = '';
  }

  async function refreshCurrentUserSilently() {
    try {
      await authStore.fetchUser();
    } catch {
      // Target user update already succeeded; ignore self-profile refresh error.
    }
  }

  async function fetchUser() {
    detailAbort?.abort();
    const targetId = props.id;
    const seq = ++fetchSeq;
    if (!targetId) {
      loadStatus.value = 'idle';
      return;
    }
    const controller = new AbortController();
    detailAbort = controller;
    loadStatus.value = 'loading';
    loadError.value = '';
    try {
      const resp = await userApi.get(targetId, controller.signal);
      if (!isCurrent(targetId) || seq !== fetchSeq) {
        return;
      }
      user.value = resp;
      loadStatus.value = 'success';
    } catch (error: unknown) {
      if (!isCurrent(targetId) || seq !== fetchSeq || isAbortError(error)) {
        return;
      }
      user.value = undefined;
      loadError.value = error instanceof Error ? error.message : t('userManagement.loadFailed');
      loadStatus.value = 'error';
    } finally {
      if (detailAbort === controller) {
        detailAbort = undefined;
      }
    }
  }

  function openEditModal() {
    if (operating.value || !user.value) {
      return;
    }
    editSubmitError.value = '';
    isEditModalOpen.value = true;
  }

  function handleEditModalOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    isEditModalOpen.value = open;
    if (!open) {
      editSubmitError.value = '';
    }
  }

  function openRoleModal() {
    if (operating.value || !user.value || !canAssignRoles.value) {
      return;
    }
    roleSubmitError.value = '';
    isRoleModalOpen.value = true;
  }

  function handleRoleModalOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    isRoleModalOpen.value = open;
    if (!open) {
      roleSubmitError.value = '';
    }
  }

  function openDisableModal() {
    if (operating.value || !user.value) {
      return;
    }
    disableSubmitError.value = '';
    isDisableModalOpen.value = true;
  }

  function handleDisableModalOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    isDisableModalOpen.value = open;
    if (!open) {
      disableSubmitError.value = '';
    }
  }

  function openDeleteModal() {
    if (operating.value || !user.value) {
      return;
    }
    deleteSubmitError.value = '';
    isDeleteModalOpen.value = true;
  }

  function handleDeleteModalOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    isDeleteModalOpen.value = open;
    if (!open) {
      deleteSubmitError.value = '';
    }
  }

  async function handleEditOk(payload: UserFormSubmitPayload) {
    if (operating.value) {
      return;
    }
    const targetId = props.id;
    editSubmitError.value = '';
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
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
        if (!isCurrent(targetId)) {
          return;
        }
        user.value = updated;
        if (targetId === authStore.user?.id) {
          await refreshCurrentUserSilently();
        }
        if (!isCurrent(targetId)) {
          return;
        }
        toast.success(t('userManagement.updated'));
        isEditModalOpen.value = false;
      });
    } catch (error: unknown) {
      if (!isCurrent(targetId) || isAbortError(error)) {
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

  async function handleRoleOk(roleIds: string[]) {
    if (operating.value) {
      return;
    }
    const targetId = props.id;
    roleSubmitError.value = '';
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    try {
      await executeOp(async () => {
        const updated = await userApi.updateRoles(
          targetId,
          { role_ids: roleIds },
          controller.signal
        );
        if (!isCurrent(targetId)) {
          return;
        }
        user.value = updated;
        if (targetId === authStore.user?.id) {
          await refreshCurrentUserSilently();
        }
        if (!isCurrent(targetId)) {
          return;
        }
        toast.success(t('userManagement.updated'));
        isRoleModalOpen.value = false;
      });
    } catch (error: unknown) {
      if (!isCurrent(targetId) || isAbortError(error)) {
        return;
      }
      roleSubmitError.value =
        error instanceof Error ? error.message : t('userManagement.saveFailed');
    } finally {
      if (opAbort === controller) {
        opAbort = undefined;
      }
    }
  }

  async function handleDisable() {
    if (operating.value) {
      return;
    }
    const targetId = props.id;
    disableSubmitError.value = '';
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    try {
      await executeOp(async () => {
        await userApi.disable(targetId, {}, controller.signal);
        if (!isCurrent(targetId)) {
          return;
        }
        toast.success(t('userManagement.disabledToast'));
        isDisableModalOpen.value = false;
        await fetchUser();
      });
    } catch (error: unknown) {
      if (!isCurrent(targetId) || isAbortError(error)) {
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

  async function handleEnable() {
    if (operating.value) {
      return;
    }
    const targetId = props.id;
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    try {
      await executeOp(async () => {
        await userApi.enable(targetId, {}, controller.signal);
        if (!isCurrent(targetId)) {
          return;
        }
        toast.success(t('userManagement.enabledToast'));
        await fetchUser();
      });
    } catch (error: unknown) {
      if (!isCurrent(targetId) || isAbortError(error)) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('userManagement.enableFailed'));
    } finally {
      if (opAbort === controller) {
        opAbort = undefined;
      }
    }
  }

  async function handleDelete() {
    if (operating.value) {
      return;
    }
    const targetId = props.id;
    deleteSubmitError.value = '';
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    try {
      await executeOp(async () => {
        await userApi.delete(targetId, controller.signal);
        if (!isCurrent(targetId)) {
          return;
        }
        toast.success(t('userManagement.deleted'));
        isDeleteModalOpen.value = false;
        await router.push('/users');
      });
    } catch (error: unknown) {
      if (!isCurrent(targetId) || isAbortError(error)) {
        return;
      }
      deleteSubmitError.value =
        error instanceof Error ? error.message : t('userManagement.deleteFailed');
    } finally {
      if (opAbort === controller) {
        opAbort = undefined;
      }
    }
  }

  watch(
    () => props.id,
    () => {
      detailAbort?.abort();
      opAbort?.abort();
      fetchSeq += 1;
      resetState();
      void fetchUser();
    },
    { immediate: true }
  );
</script>
