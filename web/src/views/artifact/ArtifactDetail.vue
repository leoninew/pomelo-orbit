<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="t('artifact.detailTitle')" />
      <div class="flex flex-wrap items-center gap-2">
        <button type="button" class="app-button" @click="goBack">
          <ArrowLeft class="size-4" aria-hidden="true" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <AppLoadingState v-if="loading" size="section" />

    <template v-else-if="artifact">
      <DetailInfoCard :title="t('artifact.sections.basic')">
        <dl class="app-detail-info-grid">
          <div class="sm:col-span-2">
            <dt>ID</dt>
            <dd class="break-all">{{ artifact.id }}</dd>
          </div>
          <div>
            <dt>{{ t('artifact.fields.name') }}</dt>
            <dd class="break-words">{{ artifact.name }}</dd>
          </div>
          <div>
            <dt>{{ t('artifact.fields.storage') }}</dt>
            <dd class="break-words">
              <ArtifactStorageDisplay
                :project-id="projectStore.activeProjectId ?? ''"
                :artifact="artifact"
              />
            </dd>
          </div>
          <div>
            <dt>{{ t('artifact.fields.imageName') }}</dt>
            <dd class="break-all">{{ artifact.image_name }}</dd>
          </div>
          <div>
            <dt>Tag</dt>
            <dd v-if="artifact.tag" class="break-all">{{ artifact.tag }}</dd>
            <dd v-else class="text-muted-foreground">-</dd>
          </div>
          <div class="sm:col-span-2">
            <dt>{{ t('artifact.fields.imageRef') }}</dt>
            <dd class="break-all">
              {{ artifact.image_ref }}
            </dd>
          </div>
          <div v-if="artifact.remote_digest" class="sm:col-span-2">
            <dt>{{ t('artifact.fields.remoteDigest') }}</dt>
            <dd class="break-all">
              {{ artifact.remote_digest }}
            </dd>
          </div>
          <div class="sm:col-span-2">
            <dt>{{ t('artifact.fields.localImageSha256') }}</dt>
            <dd class="break-all">
              {{ artifact.local_image_sha256 }}
            </dd>
          </div>
          <div>
            <dt>{{ t('artifact.fields.createdAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(artifact.created_at) }}</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard :title="t('artifact.sections.source')">
        <dl class="app-detail-info-grid">
          <div>
            <dt>{{ t('artifact.fields.pipelineRun') }}</dt>
            <dd>
              <ArtifactPipelineRunLink
                v-if="isSameProject"
                :project-id="projectStore.activeProjectId ?? ''"
                :pipeline-run-id="artifact.pipeline_run_id"
                :pipeline-run-exists="artifact.pipeline_run_exists"
              />
              <span v-else class="break-all text-foreground">
                {{ artifact.pipeline_run_id || '-' }}
              </span>
            </dd>
          </div>
          <div>
            <dt>{{ t('artifact.fields.pipeline') }}</dt>
            <dd>
              <router-link
                v-if="isSameProject && artifact.pipeline_id && projectStore.activeProjectId"
                :to="projectPath(projectStore.activeProjectId, `/pipeline/${artifact.pipeline_id}`)"
                class="app-link"
              >
                {{ artifact.pipeline_name || artifact.pipeline_id }}
              </router-link>
              <span v-else class="text-foreground">{{ artifact.pipeline_name || '-' }}</span>
            </dd>
          </div>
          <div>
            <dt>{{ t('artifact.fields.buildStage') }}</dt>
            <dd>{{ artifact.stage_name }}</dd>
          </div>
          <div>
            <dt>{{ t('artifact.fields.repository') }}</dt>
            <dd>
              <router-link
                v-if="isSameProject && artifact.repository_id && projectStore.activeProjectId"
                :to="
                  projectPath(projectStore.activeProjectId, `/repository/${artifact.repository_id}`)
                "
                class="app-link"
              >
                {{ artifact.repository_name || artifact.repository_id }}
              </router-link>
              <span v-else class="text-foreground">{{ artifact.repository_name || '-' }}</span>
            </dd>
          </div>
          <div class="sm:col-span-2">
            <dt>{{ t('artifact.fields.sourceCommitSha') }}</dt>
            <dd v-if="artifact.source_commit_sha" class="break-all">
              {{ artifact.source_commit_sha }}
            </dd>
            <dd v-else class="text-muted-foreground">-</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard v-if="hasVersionLineage" :title="t('artifact.sections.versionLineage')">
        <dl class="app-detail-info-grid">
          <div v-if="artifact.application_id && artifact.application_name">
            <dt>{{ t('artifact.fields.application') }}</dt>
            <dd>
              <router-link
                v-if="isSameProject && projectStore.activeProjectId"
                :to="
                  projectPath(
                    projectStore.activeProjectId,
                    `/application/${artifact.application_id}`
                  )
                "
                class="app-link"
              >
                {{ artifact.application_name }}
              </router-link>
              <span v-else>{{ artifact.application_name }}</span>
            </dd>
          </div>
          <div v-if="artifact.source_version_id && artifact.source_version_label">
            <dt>{{ t('artifact.fields.sourceVersion') }}</dt>
            <dd>
              <router-link
                v-if="isSameProject && projectStore.activeProjectId"
                :to="
                  projectPath(
                    projectStore.activeProjectId,
                    `/version/${artifact.source_version_id}`
                  )
                "
                class="app-link"
              >
                {{ artifact.source_version_label }}
              </router-link>
              <span v-else>{{ artifact.source_version_label }}</span>
            </dd>
          </div>
          <div v-if="artifact.generated_version_id && artifact.generated_version_label">
            <dt>{{ t('artifact.fields.generatedVersion') }}</dt>
            <dd>
              <router-link
                v-if="isSameProject && projectStore.activeProjectId"
                :to="
                  projectPath(
                    projectStore.activeProjectId,
                    `/version/${artifact.generated_version_id}`
                  )
                "
                class="app-link"
              >
                {{ artifact.generated_version_label }}
              </router-link>
              <span v-else>{{ artifact.generated_version_label }}</span>
            </dd>
          </div>
          <div
            v-if="
              artifact.generated_version_id &&
              artifact.version_component_id &&
              artifact.version_component_name
            "
          >
            <dt>{{ t('artifact.fields.versionComponent') }}</dt>
            <dd>
              <router-link
                v-if="isSameProject && projectStore.activeProjectId"
                :to="
                  projectPath(
                    projectStore.activeProjectId,
                    `/version/${artifact.generated_version_id}/component/${artifact.version_component_id}`
                  )
                "
                class="app-link"
              >
                {{ artifact.version_component_name }}
              </router-link>
              <span v-else>{{ artifact.version_component_name }}</span>
            </dd>
          </div>
        </dl>
      </DetailInfoCard>
    </template>
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft } from '@lucide/vue';
  import { computed, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { artifactApi } from '@/api/artifact/artifact';
  import ArtifactPipelineRunLink from '@/components/artifact/ArtifactPipelineRunLink.vue';
  import ArtifactStorageDisplay from '@/components/artifact/ArtifactStorageDisplay.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { useAbortableRequest } from '@/composables/useAbortableRequest';
  import { useToast } from '@/composables/useToast';
  import type { ArtifactResp } from '@/gen/proto/orbit/v1/pipeline_run/artifact';
  import { useProjectStore } from '@/stores/project';
  import { formatTime } from '@/utils/time';
  import { projectPath } from '@/router/projectScope';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();
  const artifactId = computed(() => String(route.params.id ?? ''));
  const artifactScope = computed(() => (route.query.scope === 'shared' ? 'shared' : undefined));
  const artifact = ref<ArtifactResp>();
  const { loading, execute } = useAbortableRequest();
  let requestId = 0;

  const isSameProject = computed(
    () => !artifact.value?.project_id || artifact.value.project_id === projectStore.activeProjectId
  );

  const hasVersionLineage = computed(
    () =>
      Boolean(artifact.value?.application_id && artifact.value.application_name) ||
      Boolean(artifact.value?.source_version_id && artifact.value.source_version_label) ||
      Boolean(artifact.value?.generated_version_id && artifact.value.generated_version_label) ||
      Boolean(
        artifact.value?.generated_version_id &&
        artifact.value.version_component_id &&
        artifact.value.version_component_name
      )
  );

  function goBack() {
    const projectId = projectStore.activeProjectId;
    void router.push(projectId ? projectPath(projectId, '/artifact') : '/projects');
  }

  async function fetchArtifact() {
    const projectId = projectStore.activeProjectId;
    const currentId = artifactId.value;
    const currentRequestId = ++requestId;
    artifact.value = undefined;
    if (!projectId || !currentId) {
      if (!projectId) {
        toast.error(t('artifact.selectProjectFirst'));
      }
      return;
    }
    try {
      await execute(async () => {
        const response = await artifactApi.get(
          projectId,
          currentId,
          undefined,
          artifactScope.value
        );
        if (
          currentRequestId === requestId &&
          projectStore.activeProjectId === projectId &&
          artifactId.value === currentId
        ) {
          artifact.value = response;
        }
      });
    } catch (error) {
      if (
        currentRequestId !== requestId ||
        projectStore.activeProjectId !== projectId ||
        artifactId.value !== currentId
      ) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('artifact.loadDetailFailed'));
      await router.push(projectPath(projectId, '/artifact'));
    }
  }

  watch(
    () => [projectStore.activeProjectId, artifactId.value, artifactScope.value] as const,
    () => {
      void fetchArtifact();
    },
    { immediate: true }
  );
</script>
