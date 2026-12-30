<template>
  <div class="space-y-6">
    <div class="app-toolbar-simple" role="toolbar" :aria-label="t('settings.toolbar')">
      <SearchControl
        v-model="vm.searchText"
        :placeholder="t('settings.searchPlaceholder')"
        :disabled="vm.loading || vm.operating"
        :loading="vm.loading"
        @search="vm.handleSearch"
      />
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          class="app-button"
          :disabled="vm.loading || vm.operating"
          @click="vm.fetchConfig"
        >
          <RefreshCw class="size-4" aria-hidden="true" />
          {{ t('common.refresh') }}
        </button>
        <template v-if="vm.canWriteSettings && vm.hasOpenDraftsOrResets">
          <button
            type="button"
            class="app-button"
            :disabled="vm.operating"
            @click="vm.discardAllChanges"
          >
            {{ t('settings.discardAll') }}
          </button>
          <button
            type="button"
            class="app-button-primary"
            :disabled="vm.operating || vm.dirtyChangeCount === 0"
            @click="vm.handleSave"
          >
            {{ vm.dirtyChangeCount > 1 ? t('settings.saveAll') : t('common.save') }}
          </button>
        </template>
      </div>
    </div>

    <div
      v-if="vm.config?.pending_restart"
      class="app-tip border-[var(--orbit-signal-warning-border)] bg-[var(--orbit-signal-warning-soft)] text-[var(--orbit-signal-warning-ink)]"
    >
      <p class="text-sm">{{ t('settings.restartWarning') }}</p>
    </div>
    <p v-if="vm.config?.next_config_error" class="app-field-error" role="alert">
      {{ vm.config.next_config_error }}
    </p>
    <div v-if="vm.submitError" class="flex flex-wrap items-center gap-3">
      <p class="app-field-error" role="alert">{{ vm.submitError }}</p>
      <button
        v-if="vm.revisionConflict"
        type="button"
        class="app-link text-sm"
        :disabled="vm.loading || vm.operating"
        @click="vm.fetchConfig"
      >
        {{ t('common.refresh') }}
      </button>
    </div>

    <div v-if="vm.loading" class="app-list-surface">
      <AppLoadingState />
    </div>
    <div v-else-if="vm.loadError" class="app-list-surface">
      <div class="flex flex-col items-center gap-3 py-16 text-center">
        <p class="text-sm text-destructive" role="alert">{{ vm.loadError }}</p>
        <button type="button" class="app-button" :disabled="vm.loading" @click="vm.fetchConfig">
          {{ t('common.retry') }}
        </button>
      </div>
    </div>
    <div v-else-if="vm.filteredConfig.length === 0" class="app-list-surface">
      <AppEmptyState
        :message="vm.appliedSearch.trim() ? t('settings.noMatch') : t('settings.noConfig')"
      />
    </div>
    <SettingsConfigTable
      v-else
      :items="vm.filteredConfig"
      :can-write-settings="vm.canWriteSettings"
      :operating="vm.operating"
      :dirty-change-count="vm.dirtyChangeCount"
      :drafts="vm.drafts"
      :reset-keys="vm.resetKeys"
      :field-errors="vm.fieldErrors"
      :boolean-values="vm.booleanValues"
      :error-id="vm.errorId"
      @save="vm.handleSave"
      @update-draft-text="vm.updateDraftText"
      @update-boolean="vm.updateBoolean"
      @start-edit="vm.startEdit"
      @cancel-edit="vm.cancelEdit"
      @confirm-reset="vm.confirmReset"
    />

    <SettingResetDialog
      :open="vm.isResetDialogOpen"
      :setting-key="vm.pendingResetKey"
      :busy="vm.operating"
      @update:open="vm.handleResetDialogOpenChange"
      @confirm="vm.stageReset"
    />
  </div>
</template>

<script setup lang="ts">
  import { RefreshCw } from '@lucide/vue';
  import { reactive } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import SettingResetDialog from './components/SettingResetDialog.vue';
  import SettingsConfigTable from './components/SettingsConfigTable.vue';
  import { useSettingsPage } from './useSettingsPage';

  const { t } = useI18n();
  const vm = reactive(useSettingsPage());
</script>
