<template>
  <div class="overflow-x-auto">
    <table class="app-data-table table-fixed min-w-[960px]">
      <colgroup>
        <col class="w-[20%]" />
        <col class="w-28" />
        <col />
        <col />
        <col class="w-16" />
        <col class="w-28" />
        <col class="w-40" />
      </colgroup>
      <thead>
        <tr>
          <th>{{ t('common.name') }}</th>
          <th>{{ t('common.type') }}</th>
          <th>{{ t('pipeline.fields.repository') }}</th>
          <th>{{ t('pipeline.fields.application') }}</th>
          <th>{{ t('pipeline.fields.version') }}</th>
          <th>{{ t('common.updatedAt') }}</th>
          <th>{{ t('common.operation') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="pipeline in pipelines" :key="pipeline.id">
          <td>
            <AppTruncatedText :text="pipeline.name" as-child>
              <router-link
                :to="projectId ? projectPath(projectId, `/pipeline/${pipeline.id}`) : '/projects'"
                class="app-link"
              >
                {{ pipeline.name }}
              </router-link>
            </AppTruncatedText>
          </td>
          <td>
            <AppBadge :tone="pipeline.kind === 'template' ? 'info' : 'success'" variant="category">
              {{
                pipeline.kind === 'template'
                  ? t('pipeline.kind.template')
                  : t('pipeline.kind.application')
              }}
            </AppBadge>
          </td>
          <td class="text-foreground">
            <template v-if="pipeline.kind === 'application' && pipeline.repository_id">
              <AppTruncatedText :text="pipeline.repository_name" as-child>
                <router-link
                  :to="
                    projectId
                      ? projectPath(projectId, `/repository/${pipeline.repository_id}`)
                      : '/projects'
                  "
                  class="app-link"
                >
                  {{ pipeline.repository_name }}
                </router-link>
              </AppTruncatedText>
            </template>
            <span v-else class="text-muted-foreground">{{ t('pipeline.fields.unbound') }}</span>
          </td>
          <td class="text-foreground">
            <template
              v-if="
                pipeline.kind === 'application' &&
                pipeline.application_id &&
                pipeline.application_name
              "
            >
              <AppTruncatedText :text="pipeline.application_name" as-child>
                <router-link
                  :to="
                    projectId
                      ? projectPath(projectId, `/application/${pipeline.application_id}`)
                      : '/projects'
                  "
                  class="app-link"
                >
                  {{ pipeline.application_name }}
                </router-link>
              </AppTruncatedText>
            </template>
            <span v-else class="text-muted-foreground">{{ t('pipeline.fields.unbound') }}</span>
          </td>
          <td>
            <AppBadge>v{{ pipeline.version }}</AppBadge>
          </td>
          <td class="whitespace-nowrap text-foreground">
            <AppTableTime :time="pipeline.updated_at" />
          </td>
          <td class="app-table-actions">
            <div class="flex items-center gap-3 whitespace-nowrap">
              <button
                type="button"
                class="app-link"
                :disabled="operating"
                @click="emit('edit', pipeline)"
              >
                {{ t('common.edit') }}
              </button>
              <button
                v-if="pipeline.kind === 'template'"
                type="button"
                class="app-link"
                :disabled="operating"
                @click="emit('reuse', pipeline)"
              >
                {{ t('pipeline.actions.reuse') }}
              </button>
              <button
                type="button"
                class="app-link-danger"
                :disabled="operating"
                @click="emit('delete', pipeline)"
              >
                {{ t('common.delete') }}
              </button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
  import { projectPath } from '@/router/projectScope';

  defineProps<{
    pipelines: PipelineResp[];
    projectId: string | null;
    operating: boolean;
  }>();

  const emit = defineEmits<{
    edit: [pipeline: PipelineResp];
    reuse: [pipeline: PipelineResp];
    delete: [pipeline: PipelineResp];
  }>();

  const { t } = useI18n();
</script>
