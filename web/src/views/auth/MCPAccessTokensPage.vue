<template>
  <div class="space-y-6">
    <AppToolbar class="app-toolbar-simple" :aria-label="t('mcpAccessTokens.toolbarAriaLabel')">
      <SearchControl
        v-model="searchText"
        class="shrink-0"
        :placeholder="t('mcpAccessTokens.searchPlaceholder')"
        :disabled="operating"
        :loading="loading"
        @search="handleSearch"
      />
      <div class="flex shrink-0 items-center gap-2">
        <button
          type="button"
          class="app-button"
          :disabled="operating"
          @click="showHttpGuideDialog = true"
        >
          <Plug class="size-4" aria-hidden="true" />
          {{ t('mcpAccessTokens.httpGuide.openButton') }}
        </button>
        <button
          type="button"
          class="app-button-primary"
          :disabled="operating"
          @click="openCreateDialog"
        >
          <Plus class="size-4" aria-hidden="true" />
          {{ t('mcpAccessTokens.create') }}
        </button>
      </div>
    </AppToolbar>

    <div class="app-list-surface">
      <AppLoadingState v-if="loading" />
      <div v-else-if="loadError" class="flex flex-col items-center gap-3 py-16 text-center">
        <p class="text-sm text-destructive" role="alert">{{ loadError }}</p>
        <button type="button" class="app-button" :disabled="loading" @click="loadTokens()">
          {{ t('common.retry') }}
        </button>
      </div>
      <AppEmptyState v-else-if="filteredTokens.length === 0" />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table min-w-[760px]">
          <thead>
            <tr>
              <th>{{ t('mcpAccessTokens.name') }}</th>
              <th>{{ t('mcpAccessTokens.token') }}</th>
              <th>{{ t('mcpAccessTokens.expiresAt') }}</th>
              <th>{{ t('mcpAccessTokens.createdAt') }}</th>
              <th class="w-16">&nbsp;</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="token in filteredTokens" :key="token.id">
              <td class="text-foreground">{{ token.name }}</td>
              <td><MCPAccessTokenValue :value="token.token" /></td>
              <td>
                <AppTableTime v-if="token.expires_at" :time="token.expires_at" />
                <span v-else>{{ t('mcpAccessTokens.neverExpires') }}</span>
              </td>
              <td><AppTableTime :time="token.created_at" /></td>
              <td>
                <button
                  type="button"
                  class="app-icon-button-danger"
                  :disabled="operating"
                  :title="t('mcpAccessTokens.revoke')"
                  :aria-label="t('mcpAccessTokens.revoke')"
                  @click="openRevokeDialog(token.id)"
                >
                  <Trash2 class="size-4" aria-hidden="true" />
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <AppDialog
      :open="showCreateDialog"
      :title="t('mcpAccessTokens.createDialogTitle')"
      @update:open="handleCreateDialogOpenChange"
    >
      <form class="space-y-4" novalidate @submit.prevent="createToken">
        <div class="space-y-1.5">
          <label class="app-field-label block" for="mcp-token-name">
            {{ t('mcpAccessTokens.name') }}
            <span class="text-destructive" aria-hidden="true">*</span>
          </label>
          <AppInput
            id="mcp-token-name"
            v-model="form.name"
            type="text"
            maxlength="100"
            :disabled="operating"
            :class="formError ? 'app-input-error' : ''"
            :aria-invalid="formError ? 'true' : undefined"
            :aria-describedby="formError ? 'mcp-token-name-error' : undefined"
            :placeholder="t('mcpAccessTokens.namePlaceholder')"
            @input="formError = ''"
          />
          <p v-if="formError" id="mcp-token-name-error" class="app-field-error" role="alert">
            {{ formError }}
          </p>
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label block" for="mcp-token-expiry">
            {{ t('mcpAccessTokens.expiresIn') }}
          </label>
          <SelectControl
            id="mcp-token-expiry"
            :model-value="form.expires_in_days"
            :options="expiryOptions"
            :reset-value="0"
            :disabled="operating"
            @update:model-value="form.expires_in_days = Number($event)"
          />
        </div>
        <p v-if="createError" class="app-field-error" role="alert">{{ createError }}</p>
        <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>
      </form>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          :confirm-label="t('mcpAccessTokens.create')"
          @cancel="handleCreateDialogOpenChange(false)"
          @confirm="createToken"
        />
      </template>
    </AppDialog>

    <AppDialog
      :open="showRevokeDialog"
      :title="t('mcpAccessTokens.revokeDialogTitle')"
      @update:open="handleRevokeDialogOpenChange"
    >
      <p class="text-sm text-foreground">{{ t('mcpAccessTokens.revokeConfirm') }}</p>
      <p v-if="revokeError" class="app-field-error mt-3" role="alert">{{ revokeError }}</p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          :confirm-label="t('mcpAccessTokens.revoke')"
          variant="destructive"
          @cancel="handleRevokeDialogOpenChange(false)"
          @confirm="revokeToken"
        />
      </template>
    </AppDialog>
    <MCPHTTPGuideDialog :open="showHttpGuideDialog" @update:open="showHttpGuideDialog = $event" />
  </div>
</template>

<script setup lang="ts">
  import { Plug, Plus, Trash2 } from '@lucide/vue';
  import AppToolbar from '@/components/ui/AppToolbar.vue';
  import { computed, onMounted, onUnmounted, reactive, ref } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { authApi } from '@/api/auth/auth';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import SelectControl, { type SelectOption } from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { MCPAccessTokenResp } from '@/gen/proto/orbit/v1/auth/auth';
  import { isAbortError } from '@/utils/api-error';
  import MCPAccessTokenValue from './components/MCPAccessTokenValue.vue';
  import MCPHTTPGuideDialog from './components/MCPHTTPGuideDialog.vue';

  const { t } = useI18n();
  const toast = useToast();
  const tokens = ref<MCPAccessTokenResp[]>([]);
  const loading = ref(false);
  const loadError = ref('');
  const operating = ref(false);
  const searchText = ref('');
  const appliedSearch = ref('');
  const showCreateDialog = ref(false);
  const showRevokeDialog = ref(false);
  const showHttpGuideDialog = ref(false);
  const pendingRevokeId = ref('');
  const form = reactive({ name: '', expires_in_days: 0 });
  const formError = ref('');
  const createError = ref('');
  const revokeError = ref('');

  let active = true;
  let loadSeq = 0;
  let opSeq = 0;
  let loadAbort: AbortController | undefined;
  let opAbort: AbortController | undefined;

  onUnmounted(() => {
    active = false;
    loadSeq += 1;
    opSeq += 1;
    loadAbort?.abort();
    loadAbort = undefined;
    opAbort?.abort();
    opAbort = undefined;
  });

  const expiryOptions = computed<SelectOption[]>(() => [
    { value: 0, label: t('mcpAccessTokens.neverExpires') },
    { value: 30, label: t('mcpAccessTokens.expiresIn30Days') },
    { value: 90, label: t('mcpAccessTokens.expiresIn90Days') },
    { value: 365, label: t('mcpAccessTokens.expiresIn365Days') },
  ]);

  const filteredTokens = computed(() => {
    const search = appliedSearch.value.trim().toLowerCase();
    return tokens.value.filter((token) => token.name.toLowerCase().includes(search));
  });

  function handleSearch() {
    appliedSearch.value = searchText.value;
  }

  async function loadTokens(options: { silent?: boolean } = {}) {
    const silent = Boolean(options.silent);
    const seq = ++loadSeq;
    loadAbort?.abort();
    const controller = new AbortController();
    loadAbort = controller;
    if (!silent) {
      loading.value = true;
      loadError.value = '';
    }
    try {
      const response = await authApi.listMcpAccessTokens(controller.signal);
      if (!active || seq !== loadSeq) {
        return;
      }
      tokens.value = response.items;
      loadError.value = '';
    } catch (error) {
      if (!active || seq !== loadSeq || isAbortError(error)) {
        return;
      }
      if (!silent) {
        loadError.value = error instanceof Error ? error.message : t('mcpAccessTokens.loadFailed');
      }
    } finally {
      if (loadAbort === controller) {
        loadAbort = undefined;
      }
      if (!silent && active && seq === loadSeq) {
        loading.value = false;
      }
    }
  }

  function openCreateDialog() {
    if (operating.value) {
      return;
    }
    Object.assign(form, { name: '', expires_in_days: 0 });
    formError.value = '';
    createError.value = '';
    showCreateDialog.value = true;
  }

  function handleCreateDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    showCreateDialog.value = nextOpen;
    if (!nextOpen) {
      formError.value = '';
      createError.value = '';
    }
  }

  async function createToken() {
    if (operating.value) {
      return;
    }
    formError.value = form.name.trim() ? '' : t('mcpAccessTokens.nameRequired');
    if (formError.value) {
      return;
    }
    const seq = ++opSeq;
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    operating.value = true;
    createError.value = '';
    try {
      const created = await authApi.createMcpAccessToken(
        {
          name: form.name.trim(),
          expires_in_days: form.expires_in_days,
        },
        controller.signal
      );
      if (!active || seq !== opSeq) {
        return;
      }
      showCreateDialog.value = false;
      formError.value = '';
      createError.value = '';
      if (created?.id) {
        tokens.value = [created, ...tokens.value.filter((item) => item.id !== created.id)];
      }
      toast.success(t('mcpAccessTokens.createSuccess'));
      void loadTokens({ silent: true });
    } catch (error) {
      if (!active || seq !== opSeq || isAbortError(error)) {
        return;
      }
      createError.value =
        error instanceof Error ? error.message : t('mcpAccessTokens.createFailed');
    } finally {
      if (opAbort === controller) {
        opAbort = undefined;
      }
      if (active && seq === opSeq) {
        operating.value = false;
      }
    }
  }

  function openRevokeDialog(tokenId: string) {
    if (operating.value) {
      return;
    }
    pendingRevokeId.value = tokenId;
    revokeError.value = '';
    showRevokeDialog.value = true;
  }

  function handleRevokeDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    showRevokeDialog.value = nextOpen;
    if (!nextOpen) {
      pendingRevokeId.value = '';
      revokeError.value = '';
    }
  }

  async function revokeToken() {
    if (operating.value || !pendingRevokeId.value) {
      return;
    }
    const targetId = pendingRevokeId.value;
    const seq = ++opSeq;
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    operating.value = true;
    revokeError.value = '';
    try {
      await authApi.revokeMcpAccessToken(targetId, controller.signal);
      if (!active || seq !== opSeq) {
        return;
      }
      showRevokeDialog.value = false;
      pendingRevokeId.value = '';
      revokeError.value = '';
      tokens.value = tokens.value.filter((item) => item.id !== targetId);
      toast.success(t('mcpAccessTokens.revokeSuccess'));
      void loadTokens({ silent: true });
    } catch (error) {
      if (!active || seq !== opSeq || isAbortError(error)) {
        return;
      }
      revokeError.value =
        error instanceof Error ? error.message : t('mcpAccessTokens.revokeFailed');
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
    void loadTokens();
  });
</script>
