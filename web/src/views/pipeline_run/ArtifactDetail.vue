<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" title="制品详情" />
      <div class="flex flex-wrap items-center gap-2">
        <button class="app-button h-9 px-4" @click="router.push('/pipeline-run/artifact')">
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
            <dd class="text-foreground">{{ artifact.name }}</dd>
          </div>
          <div class="flex gap-2">
            <dt>收集器</dt>
            <dd>
              <AppBadge variant="pill">{{ artifact.collector }}</AppBadge>
            </dd>
          </div>
          <div class="flex gap-2">
            <dt>构建阶段</dt>
            <dd class="min-w-0 text-foreground">{{ artifact.stage_name }}</dd>
          </div>
          <div class="flex gap-2">
            <dt>仓库</dt>
            <dd class="min-w-0">
              <router-link :to="`/repository/${artifact.repository_id}`" class="app-link">
                {{ artifact.repository_name }}
              </router-link>
            </dd>
          </div>
          <div class="flex gap-2">
            <dt>创建时间</dt>
            <dd class="text-muted-foreground">{{ formatTime(artifact.created_at) }}</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard title="流水线来源">
        <dl class="app-detail-info-grid">
          <div class="flex gap-2">
            <dt>流水线运行</dt>
            <dd class="min-w-0">
              <router-link
                :to="`/pipeline-run/${artifact.pipeline_run_id}`"
                class="app-link break-all"
              >
                {{ artifact.pipeline_run_id }}
              </router-link>
            </dd>
          </div>
          <div class="flex gap-2">
            <dt>流水线</dt>
            <dd class="min-w-0">
              <router-link :to="`/pipeline/${artifact.pipeline_id}`" class="app-link">
                {{ artifact.pipeline_name }}
              </router-link>
            </dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard v-if="hasContent" title="制品内容">
        <dl class="app-detail-info-grid">
          <div v-if="artifact.location !== undefined" class="flex gap-2 sm:col-span-2">
            <dt>位置</dt>
            <dd class="min-w-0 break-all text-foreground">{{ artifact.location }}</dd>
          </div>
          <div v-if="artifact.value_format !== undefined" class="flex gap-2">
            <dt>格式</dt>
            <dd class="text-foreground">{{ artifact.value_format }}</dd>
          </div>
          <div v-if="artifact.value !== undefined" class="flex gap-2 sm:col-span-2">
            <dt>值</dt>
            <dd class="min-w-0 flex-1">
              <pre
                class="app-code-content whitespace-pre-wrap break-all font-sans text-foreground"
                >{{ artifact.value }}</pre>
            </dd>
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

      <DetailInfoCard v-if="hasImageMetadata" title="镜像与源码">
        <dl class="app-detail-info-grid">
          <div v-if="artifact.image_ref !== undefined" class="flex gap-2 sm:col-span-2">
            <dt>镜像引用</dt>
            <dd class="app-code-content min-w-0 break-all text-foreground">
              <code>{{ artifact.image_ref }}</code>
            </dd>
          </div>
          <div v-if="artifact.collector === 'docker_image'" class="flex gap-2 sm:col-span-2">
            <dt>制品仓库</dt>
            <dd class="min-w-0 break-words text-foreground">
              <router-link
                v-if="artifact.artifact_registry_id"
                :to="`/artifact-registry/${artifact.artifact_registry_id}`"
                class="app-link"
              >
                {{ artifact.artifact_registry_name }}
              </router-link>
              <template v-else>{{ artifact.artifact_registry_name ?? '仅本地' }}</template>
            </dd>
          </div>
          <div v-if="artifact.local_image_sha256 !== undefined" class="flex gap-2 sm:col-span-2">
            <dt>本地镜像 SHA256</dt>
            <dd class="min-w-0 break-all text-foreground">
              {{ artifact.local_image_sha256 }}
            </dd>
          </div>
          <div v-if="artifact.source_commit_sha !== undefined" class="flex gap-2 sm:col-span-2">
            <dt>源码提交 SHA</dt>
            <dd class="min-w-0 break-all text-foreground">
              {{ artifact.source_commit_sha }}
            </dd>
          </div>
        </dl>
      </DetailInfoCard>
    </template>
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft } from '@lucide/vue';
  import { computed, onMounted, ref, watch } from 'vue';
  import { useRoute, useRouter } from 'vue-router';
  import { artifactApi } from '@/api/pipeline_run/artifact';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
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
  const artifactId = computed(() => route.params.id as string);
  const artifact = ref<ArtifactResp>();
  const { loading, execute } = useStatusAsync();

  const hasContent = computed(
    () =>
      artifact.value?.location !== undefined ||
      artifact.value?.value !== undefined ||
      artifact.value?.value_format !== undefined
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
  const hasImageMetadata = computed(
    () =>
      artifact.value?.collector === 'docker_image' ||
      artifact.value?.image_ref !== undefined ||
      artifact.value?.local_image_sha256 !== undefined ||
      artifact.value?.source_commit_sha !== undefined
  );

  async function fetchArtifact() {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      toast.error('请先选择项目');
      return;
    }
    artifact.value = undefined;
    try {
      await execute(async () => {
        const response = await artifactApi.get(projectId, artifactId.value);
        if (projectStore.activeProjectId === projectId) {
          artifact.value = response;
        }
      });
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '加载制品详情失败');
      router.push('/pipeline-run/artifact');
    }
  }

  watch(artifactId, fetchArtifact);
  onMounted(fetchArtifact);
</script>
