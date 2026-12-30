<template>
  <DetailInfoCard :title="t('repository.basicInfo')">
    <dl class="app-detail-info-grid">
      <div>
        <dt>{{ t('repository.name') }}</dt>
        <dd>{{ repository.name }}</dd>
      </div>
      <div>
        <dt>{{ t('repository.code') }}</dt>
        <dd>{{ repository.code }}</dd>
      </div>
      <div>
        <dt>{{ t('repository.repositoryType') }}</dt>
        <dd>
          {{
            repository.repository_type === 'local_directory'
              ? t('repository.localDirectory')
              : t('repository.remoteGit')
          }}
        </dd>
      </div>
      <div>
        <dt>{{ t('common.createdAt') }}</dt>
        <dd class="text-muted-foreground">{{ formatTime(repository.created_at) }}</dd>
      </div>
      <div>
        <dt>{{ t('common.updatedAt') }}</dt>
        <dd class="text-muted-foreground">{{ formatTime(repository.updated_at) }}</dd>
      </div>
    </dl>
  </DetailInfoCard>

  <DetailInfoCard :title="t('repository.connectionConfig')">
    <dl class="app-detail-info-grid">
      <div class="sm:col-span-2">
        <dt>
          {{
            repository.repository_type === 'local_directory'
              ? t('repository.localDirectory')
              : t('repository.repositoryUrl')
          }}
        </dt>
        <dd class="break-all">
          {{ repository.repository_url }}
        </dd>
      </div>
      <div>
        <dt>{{ t('repository.defaultBranch') }}</dt>
        <dd>{{ repository.default_branch || DEFAULT_REPOSITORY_BRANCH }}</dd>
      </div>
      <div v-if="repository.repository_type !== 'local_directory'">
        <dt>{{ t('repository.gitCredential') }}</dt>
        <dd>
          <router-link
            v-if="repository.git_credential_id && activeProjectId"
            :to="
              projectPath(activeProjectId, `/repository-credential/${repository.git_credential_id}`)
            "
            class="app-link"
          >
            {{ repository.git_credential_name }}
          </router-link>
          <span v-else class="text-muted-foreground">
            {{ t('repository.credentialUnconfigured') }}
          </span>
        </dd>
      </div>
    </dl>
  </DetailInfoCard>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import type { RepositoryResp } from '@/gen/proto/orbit/v1/repository/repository';
  import { projectPath } from '@/router/projectScope';
  import { formatTime } from '@/utils/time';
  import { DEFAULT_REPOSITORY_BRANCH } from '../repositoryForm';

  defineProps<{
    repository: RepositoryResp;
    activeProjectId: string | null;
  }>();

  const { t } = useI18n();
</script>
