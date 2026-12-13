<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="project?.name ?? t('project.detailTitle')" />
      <div class="flex flex-wrap items-center gap-2">
        <button v-if="project?.is_active" class="app-button h-9 px-4" @click="openEnvironment">
          <Server class="size-4" />
          {{ t('project.environment.title') }}
        </button>
        <button
          class="app-button h-9 px-3"
          :disabled="operating || !project"
          @click="exportHandover"
        >
          <Download class="size-4" />
          {{ t('project.exportHandover') }}
        </button>
        <button class="app-button h-9 px-3" :disabled="operating" @click="openHandoverImport">
          <Upload class="size-4" />
          {{ t('project.importHandover') }}
        </button>
        <button
          v-if="project && project.is_active"
          class="app-button-danger h-9 px-3"
          :disabled="operating"
          @click="openDeprecateModal"
        >
          <CircleMinus class="size-4" />
          {{ t('project.deprecate') }}
        </button>
        <template v-else-if="project">
          <button class="app-button h-9 px-3" :disabled="operating" @click="handleRestore">
            <RotateCcw class="size-4" />
            {{ t('project.restore') }}
          </button>
          <button class="app-button-danger h-9 px-3" :disabled="operating" @click="openDeleteModal">
            <Trash2 class="size-4" />
            {{ t('common.delete') }}
          </button>
        </template>
        <button class="app-button h-9 px-4" @click="router.push('/projects')">
          <ArrowLeft class="size-4" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <DetailInfoCard
      :title="t('userManagement.basicInfo')"
      :loading="loading"
      :editable="Boolean(project)"
      :disabled="operating"
      @edit="openEditModal"
    >
      <dl v-if="project" class="app-detail-info-grid">
        <div class="flex gap-2">
          <dt>{{ t('project.name') }}</dt>
          <dd class="text-foreground">{{ project.name }}</dd>
        </div>
        <div class="flex gap-2">
          <dt>{{ t('project.code') }}</dt>
          <dd class="text-foreground text-sm">{{ project.code }}</dd>
        </div>
        <div class="flex gap-2">
          <dt>{{ t('common.status') }}</dt>
          <dd>
            <AppBadge v-if="project.is_active" variant="status" tone="success">
              {{ t('project.active') }}
            </AppBadge>
            <AppBadge v-else variant="status" tone="default">
              <CircleMinus class="size-4 shrink-0" aria-hidden="true" />
              {{ t('project.deprecated') }}
            </AppBadge>
          </dd>
        </div>
        <div class="flex gap-2">
          <dt>{{ t('common.createdAt') }}</dt>
          <dd class="text-muted-foreground">{{ formatTime(project.created_at) }}</dd>
        </div>
        <div class="flex gap-2">
          <dt>{{ t('common.updatedAt') }}</dt>
          <dd class="text-muted-foreground">{{ formatTime(project.updated_at) }}</dd>
        </div>
      </dl>
    </DetailInfoCard>

    <DetailInfoCard :title="t('project.members')" actions-class="flex-nowrap">
      <template #actions>
        <SearchControl
          v-model="memberSearchText"
          :placeholder="t('project.searchMembersPlaceholder')"
          :loading="loadingMembers"
          class="min-w-0 flex-1"
          @search="handleMemberSearch"
        />
        <button class="app-button-primary h-9 px-3" :disabled="operating" @click="openMemberModal">
          <UserPlus class="size-4" />
          {{ t('common.add') }}
        </button>
      </template>

      <AppLoadingState v-if="loadingMembers" size="section" />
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
                  <CircleMinus
                    v-if="member.status === 'disabled'"
                    class="size-4 shrink-0"
                    aria-hidden="true"
                  />
                  {{ member.status }}
                </AppBadge>
              </td>
              <td>
                <AppBadge variant="pill">{{ member.auth_source }}</AppBadge>
              </td>
              <td><AppTableTime v-if="member.last_login_at" :time="member.last_login_at" /></td>
              <td class="app-table-actions w-20">
                <button
                  class="app-link-danger"
                  :disabled="operating"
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
      v-model:open="isEditModalOpen"
      :title="t('project.editProject')"
      width-class="w-[min(600px,calc(100vw-32px))]"
    >
      <form class="space-y-4" novalidate @submit.prevent="handleEditOk">
        <div class="space-y-1.5">
          <label class="app-field-label block" for="project-name">
            {{ t('project.name') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="project-name"
            v-model="form.name"
            type="text"
            :class="errors.name ? 'app-input-error' : ''"
            maxlength="100"
            required
            :disabled="operating"
            :aria-invalid="errors.name ? 'true' : undefined"
            @input="errors.name = ''"
          />
          <p v-if="errors.name" class="app-field-error">{{ errors.name }}</p>
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label block" for="project-code">
            {{ t('project.code') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="project-code"
            v-model="form.code"
            type="text"
            readonly
            :disabled="operating"
            aria-readonly="true"
          />
        </div>
        <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>
      </form>
      <p v-if="editSubmitError" class="app-field-error mt-3" role="alert">
        {{ editSubmitError }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          @cancel="isEditModalOpen = false"
          @confirm="handleEditOk"
        />
      </template>
    </AppDialog>

    <AppDialog v-model:open="isMemberModalOpen" :title="t('project.addMember')">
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
            :disabled="operating"
            :invalid="Boolean(memberErrors.userId)"
            @update:model-value="memberErrors.userId = ''"
          />
          <p v-if="memberErrors.userId" class="app-field-error" role="alert">
            {{ memberErrors.userId }}
          </p>
        </div>
      </div>
      <p v-if="memberSubmitError" class="app-field-error mt-3" role="alert">
        {{ memberSubmitError }}
      </p>
      <template #footer>
        <AppDialogActions :busy="operating" @cancel="closeMemberModal" @confirm="handleAddMember" />
      </template>
    </AppDialog>

    <AppDialog v-model:open="isDeprecateModalOpen" :title="t('project.deprecateProject')">
      <p class="text-sm text-foreground">
        {{ t('project.deprecateConfirmPrefix') }}
        <span>{{ project?.name }}</span>
        {{ t('project.deprecateConfirmSuffix') }}
      </p>
      <p v-if="deprecateSubmitError" class="app-field-error mt-3" role="alert">
        {{ deprecateSubmitError }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          variant="destructive"
          @cancel="isDeprecateModalOpen = false"
          @confirm="handleDeprecate"
        />
      </template>
    </AppDialog>

    <AppDialog v-model:open="isDeleteModalOpen" :title="t('project.deleteProject')">
      <p class="text-sm text-foreground">
        {{ t('project.deleteConfirm', { name: project?.name ?? '' }) }}
      </p>
      <p v-if="deleteSubmitError" class="app-field-error mt-3" role="alert">
        {{ deleteSubmitError }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          variant="destructive"
          @cancel="isDeleteModalOpen = false"
          @confirm="handleDelete"
        />
      </template>
    </AppDialog>
  </div>
</template>

<script setup lang="ts">
  import AppInput from '@/components/ui/AppInput.vue';
  import {
    ArrowLeft,
    CircleMinus,
    Download,
    RotateCcw,
    Server,
    Trash2,
    Upload,
    UserPlus,
  } from '@lucide/vue';
  import { onMounted, reactive, ref, computed } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { projectApi } from '@/api/project/project';
  import { userApi } from '@/api/user/user';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import ComboboxSelect from '@/components/ui/ComboboxSelect.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import { useStatusAsync } from '@/composables/useStatusAsync';
  import { useToast } from '@/composables/useToast';
  import { useProjectStore } from '@/stores/project';
  import type { ProjectMemberResp, ProjectResp } from '@/gen/proto/orbit/v1/project/project';
  import type { UserListResp } from '@/gen/proto/orbit/v1/user/user';
  import { formatTime } from '@/utils/time';

  const props = defineProps<{ id: string }>();
  const { t } = useI18n();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();
  const { loading, execute } = useStatusAsync();
  const { loading: operating, execute: executeOp } = useStatusAsync();

  const project = ref<ProjectResp>();
  const isEditModalOpen = ref(false);
  const isMemberModalOpen = ref(false);
  const isDeprecateModalOpen = ref(false);
  const isDeleteModalOpen = ref(false);
  const members = ref<ProjectMemberResp[]>([]);
  const memberSearchText = ref('');
  const appliedMemberSearch = ref('');
  const users = ref<UserListResp[]>([]);
  const selectedUserId = ref('');
  const form = reactive({ name: '', code: '' });
  const errors = reactive({ name: '' });
  const memberErrors = reactive({ userId: '' });
  const editSubmitError = ref('');
  const memberSubmitError = ref('');
  const deprecateSubmitError = ref('');
  const deleteSubmitError = ref('');
  const { loading: loadingMembers, execute: executeMembers } = useStatusAsync();

  const availableUsers = computed(() => {
    const memberIds = new Set(members.value.map((m) => m.id));
    return users.value.filter((u) => u.status === 'enabled' && !memberIds.has(u.id));
  });

  const userOptions = computed(() =>
    availableUsers.value.map((u) => ({
      value: u.id,
      label: u.username,
      description: u.email || undefined,
    }))
  );

  const filteredMembers = computed(() => {
    const keyword = appliedMemberSearch.value.trim().toLowerCase();
    if (!keyword) {
      return members.value;
    }
    return members.value.filter(
      (member) =>
        member.username.toLowerCase().includes(keyword) ||
        (member.email || '').toLowerCase().includes(keyword)
    );
  });

  function resetForm() {
    form.name = project.value?.name ?? '';
    form.code = project.value?.code ?? '';
    errors.name = '';
    editSubmitError.value = '';
  }

  function validate() {
    errors.name = form.name.trim() ? '' : t('project.nameRequired');
    return !errors.name;
  }

  async function fetchProject() {
    try {
      await execute(async () => {
        project.value = await projectApi.get(props.id);
      });
    } catch {
      toast.error(t('project.loadProjectFailed'));
    }
  }

  async function fetchMembers() {
    try {
      await executeMembers(async () => {
        const [memberList, userPage] = await Promise.all([
          projectApi.listMembers(props.id),
          userApi.list({ page: 1, per_page: 100 }),
        ]);
        members.value = memberList.items;
        users.value = userPage.items;
      });
    } catch {
      toast.error(t('project.loadMembersFailed'));
    }
  }

  function handleMemberSearch() {
    appliedMemberSearch.value = memberSearchText.value;
    void fetchMembers();
  }

  function openEditModal() {
    resetForm();
    isEditModalOpen.value = true;
  }

  function openEnvironment() {
    projectStore.setActiveProject(props.id);
    void router.push('/environment');
  }

  function openHandoverImport() {
    void router.push({ name: 'Projects', query: { handover: 'import' } });
  }

  function openDeprecateModal() {
    deprecateSubmitError.value = '';
    isDeprecateModalOpen.value = true;
  }

  function openDeleteModal() {
    deleteSubmitError.value = '';
    isDeleteModalOpen.value = true;
  }

  async function handleDeprecate() {
    deprecateSubmitError.value = '';
    try {
      await executeOp(async () => {
        await projectStore.deprecateProject(props.id);
        toast.success(t('project.deprecatedToast'));
        isDeprecateModalOpen.value = false;
        await fetchProject();
      });
    } catch (error: unknown) {
      deprecateSubmitError.value = error instanceof Error ? error.message : t('project.saveFailed');
    }
  }

  async function handleRestore() {
    try {
      await executeOp(async () => {
        await projectStore.restoreProject(props.id);
        toast.success(t('project.restoredToast'));
        await fetchProject();
      });
    } catch (error: unknown) {
      toast.error(error instanceof Error ? error.message : t('project.restoreFailed'));
    }
  }

  async function handleDelete() {
    deleteSubmitError.value = '';
    try {
      await executeOp(async () => {
        await projectStore.deleteProject(props.id);
        toast.success(t('project.deletedToast'));
        isDeleteModalOpen.value = false;
        await router.push('/projects');
      });
    } catch (error: unknown) {
      deleteSubmitError.value = error instanceof Error ? error.message : t('project.deleteFailed');
    }
  }

  async function exportHandover() {
    if (!project.value) {
      return;
    }
    const projectId = project.value.id;
    const projectCode = project.value.code;
    try {
      await executeOp(async () => {
        const packageDocument = await projectApi.exportHandover(projectId);
        const url = URL.createObjectURL(packageDocument);
        const anchor = document.createElement('a');
        anchor.href = url;
        anchor.download = `${projectCode || 'project'}.orbit-project-handover.json`;
        anchor.click();
        URL.revokeObjectURL(url);
        toast.success(t('project.handoverExported'));
      });
    } catch (error: unknown) {
      toast.error(error instanceof Error ? error.message : t('project.handoverExportFailed'));
    }
  }

  async function handleEditOk() {
    editSubmitError.value = '';
    if (!validate()) {
      return;
    }
    try {
      await executeOp(async () => {
        project.value = await projectStore.updateProject(props.id, {
          name: form.name.trim(),
        });
        toast.success(t('project.updated'));
        isEditModalOpen.value = false;
      });
    } catch (e: unknown) {
      editSubmitError.value = e instanceof Error ? e.message : t('project.saveFailed');
    }
  }

  function openMemberModal() {
    selectedUserId.value = '';
    memberErrors.userId = '';
    memberSubmitError.value = '';
    isMemberModalOpen.value = true;
  }

  function closeMemberModal() {
    selectedUserId.value = '';
    memberErrors.userId = '';
    memberSubmitError.value = '';
    isMemberModalOpen.value = false;
  }

  async function handleAddMember() {
    memberSubmitError.value = '';
    if (!selectedUserId.value) {
      memberErrors.userId = t('project.selectUserRequired');
      return;
    }
    try {
      await executeOp(async () => {
        const resp = await projectApi.addMember(props.id, { user_id: selectedUserId.value });
        members.value = resp.items;
        selectedUserId.value = '';
        memberErrors.userId = '';
        toast.success(t('project.memberAdded'));
        isMemberModalOpen.value = false;
      });
    } catch (e: unknown) {
      memberSubmitError.value = e instanceof Error ? e.message : t('project.addMemberFailed');
    }
  }

  async function handleRemoveMember(userId: string) {
    try {
      await executeOp(async () => {
        const resp = await projectApi.removeMember(props.id, userId);
        members.value = resp.items;
        toast.success(t('project.memberRemoved'));
      });
    } catch (e: unknown) {
      toast.error(e instanceof Error ? e.message : t('project.removeMemberFailed'));
    }
  }

  onMounted(() => {
    fetchProject();
    fetchMembers();
  });
</script>
