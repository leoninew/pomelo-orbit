<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <DetailPageHeader
      v-if="!versionsOnly"
      :items="[]"
      :title="applicationName || t('application.detail.title')"
    />
    <div class="flex min-w-0 flex-wrap items-center gap-2" :class="versionsOnly ? 'ml-auto' : ''">
      <SearchControl
        :model-value="searchText"
        :placeholder="t('application.detail.searchVersionsPlaceholder')"
        :loading="loading"
        class="w-72 min-w-0 max-w-full"
        @update:model-value="emit('update:search-text', $event)"
        @search="emit('search')"
      />
      <button
        type="button"
        class="app-button-primary"
        :disabled="!hasApplication || busy"
        @click="emit('create-version')"
      >
        <Plus class="size-4" />
        {{ t('application.detail.dialog.createVersion') }}
      </button>
      <template v-if="!versionsOnly">
        <button
          v-if="hasApplication"
          type="button"
          class="app-button"
          :disabled="busy"
          @click="emit('edit-app')"
        >
          <Pencil class="size-4" />
          {{ t('application.detail.dialog.editApplication') }}
        </button>
        <button
          v-if="hasApplication"
          type="button"
          :disabled="busy"
          class="app-button-danger"
          @click="emit('delete-app')"
        >
          <Trash2 class="size-4" />
          {{ t('common.delete') }}
        </button>
        <button type="button" class="app-button" @click="emit('back')">
          <ArrowLeft class="size-4" />
          {{ t('common.back') }}
        </button>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, Pencil, Plus, Trash2 } from '@lucide/vue';
  import { useI18n } from 'vue-i18n';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';

  defineProps<{
    versionsOnly: boolean;
    hasApplication: boolean;
    applicationName?: string;
    searchText: string;
    loading: boolean;
    busy: boolean;
  }>();

  const emit = defineEmits<{
    'update:search-text': [value: string];
    search: [];
    'create-version': [];
    'edit-app': [];
    'delete-app': [];
    back: [];
  }>();

  const { t } = useI18n();
</script>
