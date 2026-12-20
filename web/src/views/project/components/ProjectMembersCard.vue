<template>
  <DetailInfoCard :title="t('project.members')" actions-class="flex-nowrap">
    <template #actions>
      <SearchControl
        v-model="memberSearchText"
        :placeholder="t('project.searchMembersPlaceholder')"
        :loading="membersStatus === 'loading'"
        class="min-w-0 flex-1"
        @search="handleMemberSearch"
      />
      <button
        type="button"
        class="app-button-primary"
        :disabled="disabled || operating"
        @click="openMemberModal"
      >
        <UserPlus class="size-4" />
        {{ t('common.add') }}
      </button>
    </template>

    <AppLoadingState v-if="membersStatus === 'loading'" size="section" />
    <div v-else-if="membersStatus === 'error'" class="space-y-3 py-10 text-center">
      <p class="text-sm text-destructive" role="alert">
        {{ membersError || t('project.loadMembersFailed') }}
      </p>
      <button type="button" class="app-button" @click="fetchMembers">
        {{ t('common.retry') }}
      </button>
    </div>
    <AppEmptyState v-else-if="filteredMembers.length === 0" size="compact" />
    <div v-else class="overflow-x-auto">
      <table class="app-data-table min-w-[760px]">
        <thead>
          <tr>
            <th>{{ t('userManagement.username') }}</th>
            <th>{{ t('userManagement.email') }}</th>
            <th>{{ t('common.status') }}</th>
            <th>{{ t('userManagement.authSource') }}</th>
            <th>{{ t('userManagement.lastLoginAt') }}</th>
            <th class="w-20">{{ t('common.operation') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="member in filteredMembers" :key="member.id">
            <td>{{ member.username }}</td>
            <td>{{ member.email }}</td>
            <td>
              <AppBadge
                variant="status"
                :tone="member.status === 'enabled' ? 'success' : 'default'"
              >
                {{ member.status }}
              </AppBadge>
            </td>
            <td>
              <AppBadge variant="pill">{{ member.auth_source }}</AppBadge>
            </td>
            <td><AppTableTime v-if="member.last_login_at" :time="member.last_login_at" /></td>
            <td class="app-table-actions w-20">
              <button
                type="button"
                class="app-link-danger"
                :disabled="disabled || operating"
                @click="handleRemoveMember(member.id)"
              >
                {{ t('project.removeMember') }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </DetailInfoCard>

  <AppDialog
    :open="isMemberModalOpen"
    :title="t('project.addMember')"
    @update:open="handleMemberModalOpenChange"
  >
    <div class="space-y-4">
      <div class="space-y-1.5">
        <label class="app-field-label block">
          {{ t('project.selectUser') }}
          <span class="text-destructive">*</span>
        </label>
        <ComboboxSelect
          v-model="selectedUserId"
          :options="userOptions"
          :placeholder="t('project.searchUser')"
          :empty-text="t('project.noAvailableUsers')"
          :disabled="operating || loadingUsers"
          :invalid="Boolean(memberErrors.userId)"
          @update:model-value="memberErrors.userId = ''"
        />
        <p v-if="memberErrors.userId" class="app-field-error" role="alert">
          {{ memberErrors.userId }}
        </p>
        <p v-if="usersLoadError" class="app-field-error" role="alert">
          {{ usersLoadError }}
        </p>
      </div>
    </div>
    <p v-if="memberSubmitError" class="app-field-error mt-3" role="alert">
      {{ memberSubmitError }}
    </p>
    <template #footer>
      <AppDialogActions
        :busy="operating"
        @cancel="handleMemberModalOpenChange(false)"
        @confirm="handleAddMember"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { UserPlus } from '@lucide/vue';
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { projectApi } from '@/api/project/project';
  import { userApi } from '@/api/user/user';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import ComboboxSelect from '@/components/ui/ComboboxSelect.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import { useAbortableRequest } from '@/composables/useAbortableRequest';
  import { useToast } from '@/composables/useToast';
  import { PERMISSIONS } from '@/constants/permissions';
  import type { ProjectMemberResp } from '@/gen/proto/orbit/v1/project/project';
  import type { UserListResp } from '@/gen/proto/orbit/v1/user/user';
  import { useAuthStore } from '@/stores/auth';
  import { filterProjectMembers } from '../projectForm';

  const props = defineProps<{
    projectId: string;
    disabled?: boolean;
  }>();

  const { t } = useI18n();
  const toast = useToast();
  const authStore = useAuthStore();
  const { loading: operating, execute: executeOp } = useAbortableRequest();

  let active = true;
  let membersRequestSeq = 0;
  let usersRequestSeq = 0;

  onUnmounted(() => {
    active = false;
    membersRequestSeq += 1;
    usersRequestSeq += 1;
  });

  const membersStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const membersError = ref('');
  const members = ref<ProjectMemberResp[]>([]);
  const memberSearchText = ref('');
  const appliedMemberSearch = ref('');

  const isMemberModalOpen = ref(false);
  const users = ref<UserListResp[]>([]);
  const usersLoaded = ref(false);
  const loadingUsers = ref(false);
  const usersLoadError = ref('');
  const selectedUserId = ref('');
  const memberErrors = reactive({ userId: '' });
  const memberSubmitError = ref('');

  const availableUsers = computed(() => {
    const memberIds = new Set(members.value.map((member) => member.id));
    return users.value.filter((user) => user.status === 'enabled' && !memberIds.has(user.id));
  });

  const userOptions = computed(() =>
    availableUsers.value.map((user) => ({
      value: user.id,
      label: user.username,
      description: user.email || undefined,
    }))
  );

  const filteredMembers = computed(() =>
    filterProjectMembers(members.value, appliedMemberSearch.value)
  );

  function isCurrent(projectId: string): boolean {
    return active && props.projectId === projectId;
  }

  function resetMemberModalState() {
    selectedUserId.value = '';
    memberErrors.userId = '';
    memberSubmitError.value = '';
    usersLoadError.value = '';
  }

  async function fetchMembers() {
    const targetId = props.projectId;
    const seq = ++membersRequestSeq;
    membersStatus.value = 'loading';
    membersError.value = '';
    try {
      const resp = await projectApi.listMembers(targetId);
      if (!isCurrent(targetId) || seq !== membersRequestSeq) {
        return;
      }
      members.value = resp.items;
      membersStatus.value = 'success';
    } catch (error: unknown) {
      if (!isCurrent(targetId) || seq !== membersRequestSeq) {
        return;
      }
      membersError.value = error instanceof Error ? error.message : t('project.loadMembersFailed');
      membersStatus.value = 'error';
    }
  }

  async function loadUsers() {
    if (usersLoaded.value) {
      return;
    }
    if (authStore.user && !authStore.hasPermission(PERMISSIONS.USER_READ)) {
      usersLoadError.value = t('project.loadUsersFailed');
      return;
    }
    const targetId = props.projectId;
    const seq = ++usersRequestSeq;
    loadingUsers.value = true;
    usersLoadError.value = '';
    try {
      const resp = await userApi.list({ page: 1, per_page: 100 });
      if (!isCurrent(targetId) || seq !== usersRequestSeq) {
        return;
      }
      users.value = resp.items;
      usersLoaded.value = true;
    } catch (error: unknown) {
      if (!isCurrent(targetId) || seq !== usersRequestSeq) {
        return;
      }
      usersLoadError.value = error instanceof Error ? error.message : t('project.loadUsersFailed');
    } finally {
      if (isCurrent(targetId) && seq === usersRequestSeq) {
        loadingUsers.value = false;
      }
    }
  }

  function handleMemberSearch() {
    appliedMemberSearch.value = memberSearchText.value;
  }

  function openMemberModal() {
    if (props.disabled || operating.value) {
      return;
    }
    resetMemberModalState();
    isMemberModalOpen.value = true;
    void loadUsers();
  }

  function handleMemberModalOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    isMemberModalOpen.value = nextOpen;
    if (!nextOpen) {
      resetMemberModalState();
    }
  }

  async function handleAddMember() {
    if (operating.value || props.disabled) {
      return;
    }
    memberSubmitError.value = '';
    if (!selectedUserId.value) {
      memberErrors.userId = t('project.selectUserRequired');
      return;
    }
    const targetId = props.projectId;
    const userId = selectedUserId.value;
    try {
      await executeOp(async () => {
        const resp = await projectApi.addMember(targetId, { user_id: userId });
        if (!isCurrent(targetId)) {
          return;
        }
        members.value = resp.items;
        resetMemberModalState();
        isMemberModalOpen.value = false;
        toast.success(t('project.memberAdded'));
      });
    } catch (error: unknown) {
      if (!isCurrent(targetId)) {
        return;
      }
      memberSubmitError.value =
        error instanceof Error ? error.message : t('project.addMemberFailed');
    }
  }

  async function handleRemoveMember(userId: string) {
    if (operating.value || props.disabled) {
      return;
    }
    const targetId = props.projectId;
    try {
      await executeOp(async () => {
        const resp = await projectApi.removeMember(targetId, userId);
        if (!isCurrent(targetId)) {
          return;
        }
        members.value = resp.items;
        toast.success(t('project.memberRemoved'));
      });
    } catch (error: unknown) {
      if (!isCurrent(targetId)) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('project.removeMemberFailed'));
    }
  }

  watch(
    () => props.projectId,
    (nextId) => {
      membersRequestSeq += 1;
      usersRequestSeq += 1;
      members.value = [];
      membersError.value = '';
      memberSearchText.value = '';
      appliedMemberSearch.value = '';
      isMemberModalOpen.value = false;
      loadingUsers.value = false;
      resetMemberModalState();
      if (nextId) {
        void fetchMembers();
      } else {
        membersStatus.value = 'idle';
      }
    },
    { immediate: true }
  );
</script>
