<template>
  <div class="app-list-surface">
    <AppEmptyState v-if="!projectId" :message="t('credential.selectProjectFirst')" />
    <AppLoadingState v-else-if="listLoading" />
    <div v-else-if="listError" class="flex flex-col items-center gap-3 py-16 text-center">
      <p class="text-sm text-destructive" role="alert">{{ listError }}</p>
      <button type="button" class="app-button" :disabled="listLoading" @click="emit('retry')">
        {{ t('common.retry') }}
      </button>
    </div>
    <AppEmptyState v-else-if="credentials.length === 0" :message="t('credential.empty')" />
    <div v-else class="overflow-x-auto">
      <table class="app-data-table table-fixed min-w-[880px]">
        <colgroup>
          <col class="w-[24%]" />
          <col class="w-[14%]" />
          <col class="w-[18%]" />
          <col class="w-[16%]" />
          <col class="w-[16%]" />
          <col class="w-[12%]" />
        </colgroup>
        <thead>
          <tr>
            <th>{{ t('credential.fields.name') }}</th>
            <th>{{ t('credential.fields.type') }}</th>
            <th>{{ t('credential.fields.subtype') }}</th>
            <th>{{ t('common.createdAt') }}</th>
            <th>{{ t('common.updatedAt') }}</th>
            <th>{{ t('common.operation') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="cred in credentials" :key="cred.id">
            <td class="overflow-hidden">
              <AppTruncatedText :text="cred.name" as-child>
                <router-link
                  :to="
                    projectId
                      ? projectPath(projectId, `/repository-credential/${cred.id}`)
                      : '/projects'
                  "
                  class="app-link"
                >
                  {{ cred.name }}
                </router-link>
              </AppTruncatedText>
            </td>
            <td>{{ credentialTypeLabel(cred.type, t) }}</td>
            <td>
              <span class="text-sm text-muted-foreground">
                {{ credentialSubtypeLabel(cred.type, cred.subtype, t) }}
              </span>
            </td>
            <td class="text-foreground"><AppTableTime :time="cred.created_at" /></td>
            <td class="text-foreground"><AppTableTime :time="cred.updated_at" /></td>
            <td class="app-table-actions whitespace-nowrap">
              <button
                type="button"
                class="app-link mr-3"
                :disabled="operating"
                @click="emit('edit', cred)"
              >
                {{ t('common.edit') }}
              </button>
              <button
                type="button"
                class="app-link-danger"
                :disabled="operating"
                @click="emit('delete', cred)"
              >
                {{ t('common.delete') }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <ListPagination
      v-if="!listLoading && !listError && Boolean(projectId) && credentials.length > 0"
      :current="pagination.current"
      :page-size="pagination.pageSize"
      :total="pagination.total"
      :total-pages="totalPages"
      @change-page="emit('change-page', $event)"
      @change-page-size="emit('change-page-size', $event)"
    />
  </div>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import type { CredentialResp } from '@/gen/proto/orbit/v1/credential/credential';
  import { projectPath } from '@/router/projectScope';
  import { credentialSubtypeLabel, credentialTypeLabel } from '../credentialForm';

  defineProps<{
    projectId: string | null;
    credentials: CredentialResp[];
    listLoading: boolean;
    listError: string;
    operating: boolean;
    pagination: { current: number; pageSize: number; total: number };
    totalPages: number;
  }>();

  const emit = defineEmits<{
    retry: [];
    edit: [credential: CredentialResp];
    delete: [credential: CredentialResp];
    'change-page': [page: number];
    'change-page-size': [pageSize: number];
  }>();

  const { t } = useI18n();
</script>
