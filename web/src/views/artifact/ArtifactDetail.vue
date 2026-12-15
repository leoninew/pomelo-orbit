<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" title="制品详情" />
      <div class="flex flex-wrap items-center gap-2">
        <button type="button" class="app-button h-9 px-4" @click="router.push('/artifact')">
          <ArrowLeft class="size-4" />
          返回
        </button>
      </div>
    </div>

    <AppLoadingState v-if="loading" size="section" />

    <template v-else-if="artifact">
      <DetailInfoCard title="基本信息">
        <dl class="app-detail-info-grid">
          <div class="flex gap-2 sm:col-span-2">
            <dt>ID</dt>
            <dd class="min-w-0 break-all font-mono text-sm text-foreground">{{ artifact.id }}</dd>
          </div>
          <div class="flex gap-2">
            <dt>名称</dt>
            <dd class="min-w-0 break-words text-foreground">{{ artifact.name }}</dd>
          </div>
          <div class="flex gap-2">
            <dt>制品仓库</dt>
            <dd class="min-w-0 break-words text-foreground">
              <router-link
                v-if="artifact.artifact_registry_id"
                :to="`/artifact-registry/${artifact.artifact_registry_id}`"
                class="app-link"
              >
                {{ artifact.artifact_registry_name }}
              </router-link>
              <span v-else class="inline-flex flex-wrap items-center gap-1.5">
                <span>{{ artifact.artifact_registry_name }}</span>
                <AppBadge>已删除</AppBadge>
              </span>
            </dd>
          </div>
          <div class="flex gap-2">
            <dt>镜像名</dt>
            <dd class="min-w-0 break-all text-foreground">{{ artifact.image_name }}</dd>
          </div>
          <div class="flex gap-2">
            <dt>Tag</dt>
            <dd class="min-w-0 break-all font-mono text-sm text-foreground">{{ artifact.tag }}</dd>
          </div>
          <div class="flex gap-2 sm:col-span-2">
            <dt>镜像引用</dt>
            <dd class="min-w-0 break-all font-mono text-sm text-foreground">
              {{ artifact.image_ref }}
            </dd>
          </div>
          <div v-if="artifact.remote_digest" class="flex gap-2 sm:col-span-2">
            <dt>远端 Digest</dt>
            <dd class="min-w-0 break-all font-mono text-sm text-foreground">
              {{ artifact.remote_digest }}
            </dd>
          </div>
          <div class="flex gap-2 sm:col-span-2">
            <dt>本地镜像 SHA256</dt>
            <dd class="min-w-0 break-all font-mono text-sm text-foreground">
              {{ artifact.local_image_sha256 }}
            </dd>
          </div>
          <div class="flex gap-2">
            <dt>创建时间</dt>
            <dd class="text-muted-foreground">{{ formatTime(artifact.created_at) }}</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard title="构建来源">
        <dl class="app-detail-info-grid">
          <div class="flex gap-2">
            <dt>流水线运行</dt>
            <dd class="min-w-0">
              <router-link
                v-if="artifact.pipeline_run_exists"
                :to="`/pipeline-run/${artifact.pipeline_run_id}`"
                class="app-link break-all font-mono text-sm"
              >
                {{ artifact.pipeline_run_id }}
              </router-link>
              <span v-else class="inline-flex flex-wrap items-center gap-1.5">
                <span class="break-all font-mono text-sm text-muted-foreground">
                  {{ artifact.pipeline_run_id }}
                </span>
                <AppBadge>已删除</AppBadge>
              </span>
            </dd>
          </div>
          <div class="flex gap-2">
            <dt>流水线</dt>
            <dd class="min-w-0">
              <router-link
                v-if="artifact.pipeline_id"
                :to="`/pipeline/${artifact.pipeline_id}`"
                class="app-link"
              >
                {{ artifact.pipeline_name || artifact.pipeline_id }}
              </router-link>
              <span v-else class="text-foreground">{{ artifact.pipeline_name || '—' }}</span>
            </dd>
          </div>
          <div class="flex gap-2">
            <dt>构建阶段</dt>
            <dd class="min-w-0 text-foreground">{{ artifact.stage_name }}</dd>
          </div>
          <div class="flex gap-2">
            <dt>代码仓库</dt>
            <dd class="min-w-0">
              <router-link
                v-if="artifact.repository_id"
                :to="`/repository/${artifact.repository_id}`"
                class="app-link"
              >
                {{ artifact.repository_name || artifact.repository_id }}
              </router-link>
              <span v-else class="text-foreground">{{ artifact.repository_name || '—' }}</span>
            </dd>
          </div>
          <div class="flex gap-2 sm:col-span-2">
            <dt>源码提交 SHA</dt>
            <dd
              v-if="artifact.source_commit_sha"
              class="min-w-0 break-all font-mono text-sm text-foreground"
            >
              {{ artifact.source_commit_sha }}
            </dd>
            <dd v-else class="text-muted-foreground">—</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard v-if="hasVersionLineage" title="版本关联">
        <dl class="app-detail-info-grid">
          <div v-if="artifact.application_id && artifact.application_name" class="flex gap-2">
            <dt>应用</dt>
            <dd>
              <router-link :to="`/application/${artifact.application_id}`" class="app-link">
                {{ artifact.application_name }}
              </router-link>
            </dd>
          </div>
          <div
            v-if="artifact.source_version_id && artifact.source_version_label"
            class="flex gap-2"
          >
            <dt>来源版本</dt>
            <dd>
              <router-link :to="`/version/${artifact.source_version_id}`" class="app-link">
                {{ artifact.source_version_label }}
              </router-link>
            </dd>
          </div>
          <div
            v-if="artifact.generated_version_id && artifact.generated_version_label"
            class="flex gap-2"
          >
            <dt>生成版本</dt>
            <dd>
              <router-link :to="`/version/${artifact.generated_version_id}`" class="app-link">
                {{ artifact.generated_version_label }}
              </router-link>
            </dd>
          </div>
          <div
            v-if="
              artifact.generated_version_id &&
              artifact.version_component_id &&
              artifact.version_component_name
            "
            class="flex gap-2"
          >
            <dt>版本组件</dt>
            <dd>
              <router-link
                :to="`/version/${artifact.generated_version_id}/component/${artifact.version_component_id}`"
                class="app-link"
              >
                {{ artifact.version_component_name }}
              </router-link>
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
  import { useRoute, useRouter } from 'vue-router';
  import { artifactApi } from '@/api/artifact/artifact';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { useStatusAsync } from '@/composables/useStatusAsync';
  import { useToast } from '@/composables/useToast';
  import type { ArtifactResp } from '@/gen/proto/orbit/v1/pipeline_run/artifact';
  import { useProjectStore } from '@/stores/project';
  import { formatTime } from '@/utils/time';

  const route = useRoute();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();
  const artifactId = computed(() => String(route.params.id ?? ''));
  const artifact = ref<ArtifactResp>();
  const { loading, execute } = useStatusAsync();
  let requestId = 0;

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

  async function fetchArtifact() {
    const projectId = projectStore.activeProjectId;
    const currentId = artifactId.value;
    const currentRequestId = ++requestId;
    artifact.value = undefined;
    if (!projectId || !currentId) {
      if (!projectId) {
        toast.error('请先选择项目');
      }
      return;
    }
    try {
      await execute(async () => {
        const response = await artifactApi.get(projectId, currentId);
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
      toast.error(error instanceof Error ? error.message : '加载制品详情失败');
      await router.push('/artifact');
    }
  }

  watch(
    () => [projectStore.activeProjectId, artifactId.value] as const,
    () => {
      void fetchArtifact();
    },
    { immediate: true }
  );
</script>
