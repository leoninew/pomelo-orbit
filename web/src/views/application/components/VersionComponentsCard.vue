<template>
  <DetailInfoCard :title="t('application.detail.fields.components')" actions-class="flex-nowrap">
    <template #actions>
      <SearchControl
        v-model="searchText"
        :placeholder="t('application.detail.searchComponentsPlaceholder')"
        class="min-w-0 flex-1"
        @search="handleSearch"
      />
      <button v-if="editable" class="app-button-primary" :disabled="disabled" @click="emit('add')">
        <Plus class="size-4" />
        {{ t('common.add') }}
      </button>
    </template>
    <AppEmptyState v-if="filteredComponents.length === 0" size="compact" />
    <div v-else class="overflow-x-auto">
      <table class="app-data-table min-w-[960px]">
        <thead>
          <tr>
            <th>{{ t('application.detail.fields.component') }}</th>
            <th>{{ t('application.componentDetail.fields.artifactRegistry') }}</th>
            <th>{{ t('application.detail.fields.image') }}</th>
            <th>{{ t('application.componentDetail.fields.pullPolicy') }}</th>
            <th>{{ t('application.componentDetail.fields.restartPolicy') }}</th>
            <th>{{ t('common.operation') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="component in filteredComponents" :key="component.id">
            <td>
              <router-link
                :to="projectPath(projectId, `/version/${versionId}/component/${component.id}`)"
                class="app-link"
              >
                {{ component.name }}
              </router-link>
            </td>
            <td class="overflow-hidden">
              <AppTruncatedText
                v-if="component.artifact_registry_id"
                :text="component.artifact_registry_name || component.artifact_registry_id"
                as-child
              >
                <router-link
                  :to="
                    projectPath(
                      projectId,
                      `/artifact-registry/${encodeURIComponent(component.artifact_registry_id)}`
                    )
                  "
                  class="app-link"
                >
                  {{ component.artifact_registry_name || component.artifact_registry_id }}
                </router-link>
              </AppTruncatedText>
              <span v-else class="text-muted-foreground">
                {{ t('application.componentDetail.fields.publicImage') }}
              </span>
            </td>
            <td class="text-muted-foreground">
              <AppTruncatedText :text="component.image" class="max-w-xs" />
            </td>
            <td class="text-muted-foreground">{{ component.pull_policy }}</td>
            <td class="text-muted-foreground">{{ component.restart_policy }}</td>
            <td class="app-table-actions">
              <div v-if="editable" class="flex items-center gap-2">
                <button class="app-link" :disabled="disabled" @click="emit('edit', component)">
                  {{ t('common.edit') }}
                </button>
                <button
                  class="app-link-danger"
                  :disabled="disabled"
                  @click="emit('delete', component)"
                >
                  {{ t('common.delete') }}
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </DetailInfoCard>
</template>

<script setup lang="ts">
  import { Plus } from '@lucide/vue';
  import { computed, ref } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
  import { projectPath } from '@/router/projectScope';

  const props = defineProps<{
    projectId: string;
    versionId: string;
    components: VersionComponentResp[];
    editable: boolean;
    disabled: boolean;
  }>();

  const emit = defineEmits<{
    add: [];
    edit: [component: VersionComponentResp];
    delete: [component: VersionComponentResp];
  }>();

  const { t } = useI18n();
  const searchText = ref('');
  const appliedSearch = ref('');

  const filteredComponents = computed(() => {
    const keyword = appliedSearch.value.trim().toLowerCase();
    if (!keyword) {
      return props.components;
    }
    return props.components.filter(
      (component) =>
        component.name.toLowerCase().includes(keyword) ||
        component.image.toLowerCase().includes(keyword) ||
        (component.artifact_name || '').toLowerCase().includes(keyword) ||
        (component.artifact_registry_name || '').toLowerCase().includes(keyword)
    );
  });

  function handleSearch() {
    appliedSearch.value = searchText.value;
  }
</script>
