<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="pipeline?.name || '流水线详情'" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="pipeline && !isTemplate"
          class="app-button-primary"
          :disabled="saving"
          @click="openRunDialog"
        >
          <Play class="size-4" />
          运行
        </button>
        <button v-if="pipeline && isTemplate" class="app-button-primary" @click="goToInstantiation">
          <CopyPlus class="size-4" />
          复用
        </button>
        <button v-if="pipeline" class="app-button-danger" @click="deleteOpen = true">
          <Trash2 class="size-4" />
          删除
        </button>
        <button class="app-button" @click="router.push('/pipeline')">
          <ArrowLeft class="size-4" />
          返回
        </button>
      </div>
    </div>

    <AppLoadingState v-if="status === 'loading'" size="section" />
    <template v-else-if="pipeline">
      <DetailInfoCard title="基本信息" editable @edit="openInfoDialog">
        <dl class="app-detail-info-grid">
          <div>
            <dt>名称</dt>
            <dd>{{ pipeline.name }}</dd>
          </div>
          <div>
            <dt>类型</dt>
            <dd>
              <AppBadge :tone="isTemplate ? 'info' : 'success'" variant="category">
                {{ isTemplate ? '模板' : '应用' }}
              </AppBadge>
            </dd>
          </div>
          <template v-if="!isTemplate">
            <div>
              <dt>代码仓库</dt>
              <dd>
                <router-link :to="`/repository/${pipeline.repository_id}`" class="app-link">
                  {{ pipeline.repository_name }}
                </router-link>
              </dd>
            </div>
            <div>
              <dt>应用</dt>
              <dd>
                <router-link
                  v-if="hasApplicationBinding"
                  :to="`/application/${pipeline.application_id}`"
                  class="app-link"
                >
                  {{ pipeline.application_name }}
                </router-link>
                <span v-else class="text-muted-foreground">未绑定</span>
              </dd>
            </div>
          </template>
          <div>
            <dt>配置版本</dt>
            <dd>v{{ pipeline.version }}</dd>
          </div>
          <div class="sm:col-span-2">
            <dt>说明</dt>
            <dd>{{ pipeline.description || '未填写' }}</dd>
          </div>
          <div>
            <dt>创建时间</dt>
            <dd class="text-muted-foreground">{{ formatTime(pipeline.created_at) }}</dd>
          </div>
          <div>
            <dt>更新时间</dt>
            <dd class="text-muted-foreground">{{ formatTime(pipeline.updated_at) }}</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard v-if="!isTemplate" title="来源与版本">
        <dl class="app-detail-info-grid">
          <div>
            <dt>来源模板</dt>
            <dd>
              <router-link :to="`/pipeline/${pipeline.source_pipeline_id}`" class="app-link">
                {{ pipeline.source_template_name }} v{{ pipeline.source_template_version }}
              </router-link>
            </dd>
          </div>
          <div v-if="hasApplicationBinding">
            <dt>来源版本</dt>
            <dd>{{ versionStrategyLabel }}</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard title="构建阶段">
        <template #actions>
          <button
            v-if="outdatedStages.length > 0"
            class="app-button-warning"
            :disabled="saving"
            @click="updateOutdatedStages"
          >
            <RefreshCw class="size-4" :class="updatingStages ? 'animate-spin' : ''" />
            {{
              updatingStages
                ? `正在更新 ${updatedStageCount}/${stagesToUpdateCount} 个构建阶段`
                : '更新'
            }}
          </button>
          <button class="app-button-primary" @click="openStageDialog()">
            <Plus class="size-4" />
            引入阶段
          </button>
        </template>
        <StageViewTabs v-if="pipeline.stage_nodes.length > 0" v-model="stagesView" />
        <AppEmptyState v-if="pipeline.stage_nodes.length === 0" size="compact" />
        <div v-else-if="stagesView === 'list'" class="overflow-x-auto">
          <table class="app-data-table min-w-[920px]">
            <thead>
              <tr>
                <th>#</th>
                <th>名称</th>
                <th>镜像</th>
                <th>版本</th>
                <th>依赖</th>
                <th v-if="hasApplicationBinding">组件映射</th>
                <th class="w-32">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="stage in orderedStages" :key="stage.id">
                <td>{{ stage.sort_order }}</td>
                <td>
                  <router-link
                    :to="`/pipeline-stage/${stage.source_template_stage_id}`"
                    class="app-link"
                  >
                    {{ stage.name }}
                  </router-link>
                </td>
                <td class="text-foreground">
                  <AppTruncatedText :text="stage.image" class="max-w-xs" />
                </td>
                <td>
                  <div class="flex items-center gap-2">
                    <span>v{{ stage.source_template_stage_version }}</span>
                    <AppBadge v-if="isStageOutdated(stage)" variant="pill" tone="warning">
                      v{{ stage.latest_template_stage_version }}
                    </AppBadge>
                  </div>
                </td>
                <td>
                  <div class="flex flex-wrap gap-1">
                    <AppBadge v-for="dependency in stage.depends_on" :key="dependency">
                      {{ stageName(dependency) }}
                    </AppBadge>
                  </div>
                </td>
                <td v-if="hasApplicationBinding">
                  <div class="flex flex-wrap gap-1">
                    <AppBadge
                      v-for="artifact in mappedArtifacts(stage)"
                      :key="artifact.name"
                      variant="pill"
                    >
                      {{ artifact.component_name }}
                    </AppBadge>
                  </div>
                </td>
                <td class="app-table-actions">
                  <div class="flex items-center gap-3">
                    <button class="app-link" @click="openStageDialog(stage)">编辑</button>
                    <button class="app-link-danger" @click="removeStage(stage)">删除</button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else class="p-6">
          <div class="h-[500px]">
            <StageDAGView :stages="orderedStages" :animated="true" />
          </div>
        </div>
      </DetailInfoCard>

      <DetailInfoCard v-if="!isTemplate && imageOutputs.length" title="镜像推送">
        <div class="overflow-x-auto">
          <table class="app-data-table min-w-[920px]">
            <thead>
              <tr>
                <th>构建阶段</th>
                <th>制品名</th>
                <th>制品仓库</th>
                <th>目标镜像名</th>
                <th>推送地址</th>
                <th class="w-32">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="output in imageOutputs"
                :key="`${output.stage.id}:${output.artifact.name}`"
              >
                <td>{{ output.stage.name }}</td>
                <td>{{ output.artifact.name }}</td>
                <td>
                  <router-link
                    v-if="output.artifact.registry_id"
                    :to="`/artifact-registry/${output.artifact.registry_id}`"
                    class="app-link"
                  >
                    {{ output.artifact.registry_name }}
                  </router-link>
                  <span v-else class="text-muted-foreground">未配置</span>
                </td>
                <td>
                  <code v-if="output.artifact.image_name" class="break-all font-sans">
                    {{ output.artifact.image_name }}
                  </code>
                  <span v-else class="text-muted-foreground">—</span>
                </td>
                <td>
                  <code
                    v-if="output.artifact.registry_host && output.artifact.image_name"
                    class="break-all font-sans"
                  >
                    {{
                      archiveImageRef(
                        output.artifact.registry_host,
                        output.artifact.registry_namespace,
                        output.artifact.image_name,
                        archivePreviewTag
                      )
                    }}
                  </code>
                  <span v-else class="text-muted-foreground">—</span>
                </td>
                <td class="app-table-actions">
                  <div class="flex items-center gap-3">
                    <button class="app-link" :disabled="saving" @click="openArchiveDialog(output)">
                      配置
                    </button>
                    <button
                      v-if="output.artifact.registry_id"
                      class="app-link-danger"
                      :disabled="saving"
                      @click="updateImagePush(output)"
                    >
                      清除
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </DetailInfoCard>

      <DetailInfoCard :title="isTemplate ? '变量配置' : '变量管理'">
        <template #actions>
          <button class="app-button-primary" @click="openAddVariableDialog">
            <Plus class="size-4" />
            添加自定义变量
          </button>
        </template>
        <VariableDeclarationsTable
          :variables="pipelineVariableRows"
          :readonly="false"
          :allow-override="true"
          @edit="openEditVariableDialog"
          @delete="deleteVariable"
          @override="openOverrideVariableDialog"
        />
      </DetailInfoCard>
    </template>

    <AppDialog v-model:open="infoOpen" title="编辑流水线">
      <form class="space-y-4" @submit.prevent="saveInfo">
        <div class="space-y-1.5">
          <label class="app-field-label block">
            名称
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            v-model="infoForm.name"
            :class="infoErrors.name ? 'app-input-error' : ''"
            :aria-invalid="infoErrors.name ? 'true' : undefined"
            @input="infoErrors.name = ''"
          />
          <p v-if="infoErrors.name" class="app-field-error" role="alert">
            {{ infoErrors.name }}
          </p>
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label block">说明</label>
          <AppInput v-model="infoForm.description" />
        </div>
        <div v-if="!isTemplate" class="space-y-1.5">
          <label class="app-field-label block">应用</label>
          <ComboboxSelect
            v-model="infoForm.applicationId"
            :options="applicationOptions"
            :disabled="!canBindApplication"
            :invalid="Boolean(infoErrors.applicationId)"
            :placeholder="canBindApplication ? '可选' : '未绑定'"
            @update:model-value="infoErrors.applicationId = ''"
          />
          <p v-if="infoErrors.applicationId" class="app-field-error" role="alert">
            {{ infoErrors.applicationId }}
          </p>
        </div>
        <p v-if="infoError" class="app-field-error" role="alert">{{ infoError }}</p>
      </form>
      <template #footer>
        <AppDialogActions :busy="saving" @cancel="infoOpen = false" @confirm="saveInfo" />
      </template>
    </AppDialog>

    <AppDialog
      v-model:open="stageOpen"
      :title="editingStage ? '编辑阶段' : '添加阶段'"
      width-class="w-[min(760px,calc(100vw-32px))]"
    >
      <form class="space-y-4" @submit.prevent="saveStage">
        <div v-if="!editingStage" class="space-y-1.5">
          <label class="app-field-label">
            阶段
            <span class="text-destructive">*</span>
          </label>
          <ComboboxSelect
            v-model="stageForm.source_template_stage_id"
            :options="stageTemplateOptions"
            placeholder="选择阶段"
            :invalid="Boolean(stageError) && !stageForm.source_template_stage_id"
            @update:model-value="selectStageTemplate"
          />
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label">排序</label>
          <AppInput v-model.number="stageForm.sort_order" type="number" min="0" />
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label">
            名称
            <span class="text-destructive">*</span>
          </label>
          <AppInput v-model="stageForm.name" />
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label">说明</label>
          <AppInput v-model="stageForm.description" />
        </div>
        <fieldset class="space-y-2">
          <legend class="app-field-label">依赖阶段</legend>
          <label
            v-for="stage in otherStages"
            :key="stage.id"
            class="flex items-center gap-2 text-sm text-foreground"
          >
            <input
              v-model="stageForm.depends_on"
              type="checkbox"
              :value="stage.id"
              class="app-checkbox"
            />
            {{ stage.name }}
          </label>
        </fieldset>
        <p v-if="stageError" class="app-field-error" role="alert">{{ stageError }}</p>
      </form>
      <template #title-actions>
        <button
          v-if="editingStage?.latest_template_stage_version"
          type="button"
          class="app-button-warning shrink-0"
          @click="openTemplateUpdate"
        >
          更新至模板 v{{ editingStage.latest_template_stage_version }}
        </button>
      </template>
      <template #footer>
        <AppDialogActions :busy="saving" @cancel="stageOpen = false" @confirm="saveStage" />
      </template>
    </AppDialog>

    <AppDialog v-model:open="archiveOpen" title="配置镜像推送">
      <form v-if="editingImageOutput" class="space-y-4" @submit.prevent="saveImagePush">
        <p class="break-words text-muted-foreground">
          {{ editingImageOutput.stage.name }} / {{ editingImageOutput.artifact.name }}
        </p>
        <div class="space-y-1.5">
          <label for="archive-registry" class="app-field-label">
            制品仓库
            <span class="text-destructive">*</span>
          </label>
          <SelectControl
            id="archive-registry"
            v-model="archiveForm.registry_id"
            :options="registryOptions"
            :placeholder="registriesLoading ? '正在加载仓库…' : '选择制品仓库'"
            :disabled="saving || registriesLoading || !!registryLoadError"
            :invalid="!!archiveErrors.registry_id"
            :aria-invalid="!!archiveErrors.registry_id"
            :aria-describedby="archiveErrors.registry_id ? 'archive-registry-error' : undefined"
            @update:model-value="archiveErrors.registry_id = ''"
          />
          <p
            v-if="archiveErrors.registry_id"
            id="archive-registry-error"
            class="app-field-error"
            role="alert"
          >
            {{ archiveErrors.registry_id }}
          </p>
        </div>
        <div class="space-y-1.5">
          <label for="archive-image" class="app-field-label">
            目标镜像名
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="archive-image"
            v-model="archiveForm.image_name"
            placeholder="orders-api"
            :disabled="saving"
            :class="{ 'app-input-error': archiveErrors.image_name }"
            :aria-invalid="!!archiveErrors.image_name"
            :aria-describedby="archiveErrors.image_name ? 'archive-image-error' : undefined"
            @update:model-value="archiveErrors.image_name = ''"
          />
          <p
            v-if="archiveErrors.image_name"
            id="archive-image-error"
            class="app-field-error"
            role="alert"
          >
            {{ archiveErrors.image_name }}
          </p>
        </div>
        <dl class="space-y-1.5">
          <dt class="app-field-label">推送地址预览</dt>
          <dd v-if="archivePreview" class="break-all font-sans">
            {{ archivePreview }}
          </dd>
          <dd v-else class="text-muted-foreground">—</dd>
        </dl>
        <p v-if="registryLoadError" class="app-field-error" role="alert">{{ registryLoadError }}</p>
        <p v-if="archiveSubmitError" class="app-field-error" role="alert">
          {{ archiveSubmitError }}
        </p>
      </form>
      <template #footer>
        <AppDialogActions
          :busy="saving"
          :confirm-disabled="registriesLoading || !!registryLoadError"
          confirm-label="保存"
          @cancel="archiveOpen = false"
          @confirm="saveImagePush"
        />
      </template>
    </AppDialog>

    <AppDialog v-model:open="templateUpdateOpen" title="更新至模板">
      <AppLoadingState v-if="templateUpdateLoading" size="compact" />
      <div v-else-if="templateUpdatePreview" class="space-y-3">
        <div
          v-for="difference in templateUpdatePreview.differences"
          :key="difference.field"
          class="grid gap-2 border-b border-border pb-3 text-sm last:border-0"
        >
          <p class="font-medium text-foreground">
            {{ templateUpdateFieldLabel(difference.field) }}
          </p>
          <div class="grid gap-2 sm:grid-cols-2">
            <pre
              class="app-code-content whitespace-pre-wrap break-words rounded-md border border-border bg-background p-2.5 text-muted-foreground"
              >{{ difference.current }}</pre>
            <pre
              class="app-code-content whitespace-pre-wrap break-words rounded-md border border-border bg-background p-2.5 text-foreground"
              >{{ difference.target }}</pre>
          </div>
        </div>
        <p class="text-sm text-muted-foreground">私有名称、说明、依赖、排序和制品配置将保留。</p>
      </div>
      <template #footer>
        <AppDialogActions
          :busy="saving"
          confirm-label="更新并保存"
          :confirm-disabled="!templateUpdatePreview?.available"
          @cancel="templateUpdateOpen = false"
          @confirm="applyTemplateUpdate"
        />
      </template>
    </AppDialog>

    <AppDialog v-model:open="runOpen" title="运行流水线">
      <AppLoadingState v-if="runLoading" size="compact" />
      <form v-else class="space-y-4" @submit.prevent="runPipeline">
        <div class="space-y-1.5">
          <label for="pipeline-run-repository-ref" class="app-field-label block">
            分支或标签
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="pipeline-run-repository-ref"
            v-model="runForm.repositoryRef"
            :class="runFieldError ? 'app-input-error' : ''"
            :aria-describedby="runFieldError ? 'pipeline-run-repository-ref-error' : undefined"
            :aria-invalid="Boolean(runFieldError)"
            @input="clearRunFieldError"
          />
          <p
            v-if="runFieldError"
            id="pipeline-run-repository-ref-error"
            class="app-field-error"
            role="alert"
          >
            {{ runFieldError }}
          </p>
        </div>
        <p v-if="runLoadError" class="app-field-error" role="alert">{{ runLoadError }}</p>
        <p v-if="runError" class="app-field-error" role="alert">{{ runError }}</p>
      </form>
      <template #footer>
        <AppDialogActions
          :busy="saving"
          :confirm-disabled="runLoading || Boolean(runLoadError)"
          @cancel="runOpen = false"
          @confirm="runPipeline"
        />
      </template>
    </AppDialog>

    <AppDialog
      v-model:open="variableOpen"
      :title="editingVariableName ? '编辑变量' : overridingVariableName ? '覆盖变量' : '添加变量'"
    >
      <form class="space-y-4" @submit.prevent="saveVariable">
        <div class="space-y-1.5">
          <label class="app-field-label">
            变量名
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            v-model="variableForm.name"
            :disabled="Boolean(editingVariableName || overridingVariableName)"
            :class="variableError ? 'app-input-error' : ''"
          />
          <p v-if="variableError" class="app-field-error">{{ variableError }}</p>
        </div>
        <label class="flex items-center gap-2 text-sm text-foreground">
          <input v-model="variableForm.secret" type="checkbox" class="app-checkbox" />
          敏感变量
        </label>
        <div class="space-y-1.5">
          <label class="app-field-label">说明</label>
          <AppInput v-model="variableForm.description" />
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label">当前值</label>
          <AppInput
            v-model="variableForm.value"
            :type="variableForm.secret ? 'password' : 'text'"
          />
          <p v-if="variableOriginalHint" class="app-field-hint">{{ variableOriginalHint }}</p>
        </div>
      </form>
      <template #footer>
        <AppDialogActions :busy="saving" @cancel="variableOpen = false" @confirm="saveVariable" />
      </template>
    </AppDialog>

    <AppDialog v-model:open="deleteOpen" title="删除流水线">
      <p class="text-sm text-muted-foreground">删除后不能恢复。运行和制品历史会保留其执行快照。</p>
      <p v-if="deleteError" class="app-field-error mt-3">{{ deleteError }}</p>
      <template #footer>
        <AppDialogActions
          :busy="saving"
          confirm-label="删除"
          variant="destructive"
          @cancel="deleteOpen = false"
          @confirm="deletePipeline"
        />
      </template>
    </AppDialog>
  </div>
</template>

<script setup lang="ts">
  import AppInput from '@/components/ui/AppInput.vue';
  import { ArrowLeft, CopyPlus, Play, Plus, RefreshCw, Trash2 } from '@lucide/vue';
  import { computed, onMounted, reactive, ref, watch } from 'vue';
  import { useRoute, useRouter } from 'vue-router';
  import { ensureProjectExecutionReady } from '@/router/projectReadiness';
  import { applicationApi } from '@/api/application/application';
  import { pipelineApi } from '@/api/pipeline/pipeline';
  import { artifactRegistryApi } from '@/api/artifact_registry/artifactRegistry';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { archiveImageNameError, archiveImageRef, stageArchiveBindings } from './archiveBindings';
  import { pipelineStageApi } from '@/api/pipeline/pipeline_stage';
  import { pipelineRunApi } from '@/api/pipeline_run/pipeline_run';
  import { repositoryApi } from '@/api/repository/repository';
  import { useProjectStore } from '@/stores/project';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import StageViewTabs from '@/components/pipeline/StageViewTabs.vue';
  import ComboboxSelect, { type ComboboxOptionValue } from '@/components/ui/ComboboxSelect.vue';
  import { useStatusAsync } from '@/composables/useStatusAsync';
  import { useToast } from '@/composables/useToast';
  import { formatTime } from '@/utils/time';
  import type { VariableDeclarationReq, VariableResp } from '@/gen/proto/orbit/v1/common/common';
  import type {
    ArtifactArchiveBindingReq,
    ArtifactConfigResp,
    PipelineStageNodeResp,
    PipelineStageTemplateUpdatePreviewResp,
  } from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';
  import type { ApplicationResp } from '@/gen/proto/orbit/v1/application/application';
  import type { ArtifactRegistryResp } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
  import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
  import StageDAGView from '@/components/pipeline/StageDAGView.vue';
  import VariableDeclarationsTable from '@/components/pipeline/VariableDeclarationsTable.vue';
  import {
    activeVariableConfiguration,
    editableVariableConfiguration,
    effectiveVariableValue,
    formatVariableValue,
    toVariableDeclarationRequest,
    variableOverrideState,
  } from '@/utils/variableDeclaration';

  const route = useRoute();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();

  function selectedProjectId(): string {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      throw new Error('请先选择项目');
    }
    return projectId;
  }
  const { status, execute } = useStatusAsync();
  const { loading: saving, execute: executeSave } = useStatusAsync();
  const pipelineId = computed(() => String(route.params.id));
  const pipeline = ref<PipelineResp>();
  const stagesView = ref<'list' | 'dag'>('list');
  const updatingStages = ref(false);
  const updatedStageCount = ref(0);
  const stagesToUpdateCount = ref(0);
  const infoOpen = ref(false);
  const stageOpen = ref(false);
  const templateUpdateOpen = ref(false);
  const templateUpdateLoading = ref(false);
  const templateUpdatePreview = ref<PipelineStageTemplateUpdatePreviewResp>();
  const runOpen = ref(false);
  const runLoading = ref(false);
  const variableOpen = ref(false);
  const deleteOpen = ref(false);
  const editingStage = ref<PipelineStageNodeResp>();
  const stageTemplates = ref<
    import('@/gen/proto/orbit/v1/pipeline/pipeline_stage').PipelineStageResp[]
  >([]);
  const infoError = ref('');
  const infoErrors = reactive({ name: '', applicationId: '' });
  const applications = ref<ApplicationResp[]>([]);
  const stageError = ref('');
  type ImageOutput = { stage: PipelineStageNodeResp; artifact: ArtifactConfigResp };
  const archiveOpen = ref(false);
  const editingImageOutput = ref<ImageOutput>();
  const archiveForm = reactive({ registry_id: '', image_name: '' });
  const archiveErrors = reactive({ registry_id: '', image_name: '' });
  const archivePreviewTag = '<runtime_datetime>';
  const archiveRegistries = ref<ArtifactRegistryResp[]>([]);
  const registriesLoading = ref(false);
  const registryLoadError = ref('');
  const archiveSubmitError = ref('');
  let archiveRegistryLoadId = 0;
  const variableError = ref('');
  const deleteError = ref('');
  const runFieldError = ref('');
  const runLoadError = ref('');
  const runError = ref('');
  const infoForm = reactive({ name: '', description: '', applicationId: '' });
  const stageForm = reactive({
    source_template_stage_id: '',
    name: '',
    depends_on: [] as string[],
    sort_order: 0,
    description: '',
  });
  const runForm = reactive({ repositoryRef: '' });
  const variableForm = reactive({
    name: '',
    value: '',
    description: '',
    secret: false,
    stageId: '',
    stageName: '',
  });
  const editingVariableName = ref('');
  const overridingVariableName = ref('');
  const variableOriginalHint = ref('');

  const isTemplate = computed(() => pipeline.value?.kind === 'template');
  const hasApplicationBinding = computed(() =>
    Boolean(pipeline.value?.application_id && pipeline.value.application_name)
  );
  const canBindApplication = computed(() => !isTemplate.value && !pipeline.value?.application_id);
  const applicationOptions = computed(() => {
    const options = applications.value.map((application) => ({
      value: application.id,
      label: application.name,
    }));
    const currentID = pipeline.value?.application_id;
    if (currentID && !options.some((option) => option.value === currentID)) {
      options.unshift({
        value: currentID,
        label: pipeline.value?.application_name || currentID,
      });
    }
    return options;
  });
  const orderedStages = computed(() =>
    [...(pipeline.value?.stage_nodes || [])].sort(
      (left, right) => left.sort_order - right.sort_order
    )
  );
  const imageOutputs = computed(() =>
    orderedStages.value.flatMap((stage) =>
      stage.artifacts
        .filter((artifact) => artifact.collector === 'docker_image')
        .map((artifact) => ({ stage, artifact }))
    )
  );
  const registryOptions = computed(() =>
    archiveRegistries.value.map((registry) => {
      const prefix = registry.namespace ? `${registry.host}/${registry.namespace}` : registry.host;
      return { value: registry.id, label: `${registry.name} (${prefix})` };
    })
  );
  const archivePreview = computed(() => {
    const registry = archiveRegistries.value.find(({ id }) => id === archiveForm.registry_id);
    const imageName = archiveForm.image_name.trim();
    return registry && imageName
      ? archiveImageRef(registry.host, registry.namespace, imageName, archivePreviewTag)
      : '';
  });
  const outdatedStages = computed(() => orderedStages.value.filter(isStageOutdated));
  const otherStages = computed(() =>
    orderedStages.value.filter((stage) => stage.id !== editingStage.value?.id)
  );
  const stageTemplateOptions = computed(() =>
    stageTemplates.value.map((stage) => ({
      value: stage.id,
      label: `${stage.name} v${stage.version}`,
    }))
  );
  const versionStrategyLabel = computed(() =>
    pipeline.value?.version_fork_strategy === 'fixed'
      ? `固定版本 ${pipeline.value.fixed_version_label || ''}`
      : pipeline.value?.version_fork_strategy === 'latest'
        ? '最新版本'
        : '未绑定组件制品'
  );
  const pipelineVariableRows = computed(() => pipeline.value?.variables ?? []);
  const pipelineCustomVariables = computed(() =>
    pipelineConfigurationRequests(pipelineVariableRows.value)
  );

  function stageName(id: string) {
    return pipeline.value?.stage_nodes.find((stage) => stage.id === id)?.name || id;
  }
  function isStageOutdated(stage: PipelineStageNodeResp) {
    return (
      stage.latest_template_stage_version !== undefined && stage.latest_template_stage_version > 0
    );
  }
  function mappedArtifacts(stage: PipelineStageNodeResp) {
    return stage.artifacts.filter((artifact) => artifact.component_name);
  }
  function displayVariableValue(value: unknown) {
    return value == null ? '' : String(value);
  }

  function clearRunFieldError() {
    runFieldError.value = '';
  }

  async function fetchPipeline() {
    try {
      await execute(async () => {
        pipeline.value = await pipelineApi.get(selectedProjectId(), pipelineId.value);
      });
      await loadStageTemplates();
    } catch (reason) {
      toast.error(reason instanceof Error ? reason.message : '加载流水线失败');
      await router.push('/pipeline');
    }
  }

  async function loadStageTemplates() {
    const response = await pipelineStageApi.list(selectedProjectId(), {
      per_page: 100,
    });
    stageTemplates.value = response.items;
  }

  function selectStageTemplate(value: ComboboxOptionValue) {
    const stage = stageTemplates.value.find((item) => item.id === String(value));
    if (!stage) {
      return;
    }
    Object.assign(stageForm, {
      name: stage.name,
      description: stage.description,
    });
  }

  async function openInfoDialog() {
    if (!pipeline.value) {
      return;
    }
    Object.assign(infoForm, {
      name: pipeline.value.name,
      description: pipeline.value.description,
      applicationId: pipeline.value.application_id || '',
    });
    Object.assign(infoErrors, { name: '', applicationId: '' });
    infoError.value = '';
    applications.value = [];
    if (!isTemplate.value && !pipeline.value.application_id) {
      const projectId = selectedProjectId();
      if (!projectId) {
        toast.error('请先选择项目');
        return;
      }
      try {
        const page = await applicationApi.list(projectId, {
          per_page: 100,
        });
        applications.value = page.items;
      } catch (reason) {
        toast.error(reason instanceof Error ? reason.message : '加载应用列表失败');
        return;
      }
    }
    infoOpen.value = true;
  }

  async function saveInfo() {
    infoErrors.name = infoForm.name.trim() ? '' : '请输入流水线名称';
    infoErrors.applicationId = '';
    infoError.value = '';
    if (infoErrors.name) {
      return;
    }
    const payload: {
      name: string;
      description: string;
      application_id?: string;
    } = {
      name: infoForm.name.trim(),
      description: infoForm.description,
    };
    if (canBindApplication.value && infoForm.applicationId) {
      payload.application_id = infoForm.applicationId;
    }
    try {
      await executeSave(async () => {
        pipeline.value = await pipelineApi.update(selectedProjectId(), pipelineId.value, payload);
        infoOpen.value = false;
        toast.success('流水线信息已保存');
      });
    } catch (reason) {
      infoError.value = reason instanceof Error ? reason.message : '保存失败';
    }
  }

  function declarationScopeKey(name: string, stageId: string) {
    return name + '\x00' + stageId;
  }

  function variableScopeKey(variable: VariableResp) {
    return declarationScopeKey(variable.name, variable.stage_binding?.stage_id || '');
  }

  function requestScopeKey(variable: VariableDeclarationReq) {
    return declarationScopeKey(variable.name, variable.stage_id || '');
  }

  function pipelineConfigurationRequests(variables: VariableResp[]) {
    const requests = new Map<string, VariableDeclarationReq>();
    for (const variable of variables) {
      const configuration = editableVariableConfiguration(variable);
      if (!configuration) {
        continue;
      }
      const stageId = variable.scope === 'stage' ? variable.stage_binding?.stage_id || '' : '';
      const request = toVariableDeclarationRequest({
        name: variable.name,
        description: configuration.description,
        default: configuration.default,
        value: configuration.value,
        secret: configuration.secret,
        source: 'pipeline_custom',
        editable: true,
        stage_id: stageId,
      });
      requests.set(requestScopeKey(request), request);
    }
    return [...requests.values()];
  }

  function pipelineVariableRequestsWith(
    nextVariable?: VariableDeclarationReq,
    removeScopeKey?: string
  ) {
    const next = pipelineCustomVariables.value.filter(
      (variable) =>
        requestScopeKey(variable) !== removeScopeKey &&
        (!nextVariable || requestScopeKey(variable) !== requestScopeKey(nextVariable))
    );
    return nextVariable ? [...next, nextVariable] : next;
  }

  function formatOriginalHint(variable: VariableResp) {
    const { original } = variableOverrideState(variable);
    if (original) {
      const text = formatVariableValue(original.configuration, '已设置');
      if (!text) {
        return '';
      }
      const label =
        original.source === 'template'
          ? '原模板值'
          : original.source === 'global'
            ? '原全局值'
            : '原默认值';
      return `${label}：${text}`;
    }
    if (variable.scope === 'stage' && !variable.stage_override) {
      const base = activeVariableConfiguration(variable);
      const text = formatVariableValue(base, '已设置');
      if (!text) {
        return '';
      }
      const label =
        variable.global_configuration && base === variable.global_configuration
          ? '原全局值'
          : '原默认值';
      return `${label}：${text}`;
    }
    return '';
  }

  function openAddVariableDialog() {
    Object.assign(variableForm, {
      name: '',
      value: '',
      description: '',
      secret: false,
      stageId: '',
      stageName: '',
    });
    editingVariableName.value = '';
    overridingVariableName.value = '';
    variableOriginalHint.value = '';
    variableError.value = '';
    variableOpen.value = true;
  }

  function openEditVariableDialog(variable: VariableResp) {
    const configuration = editableVariableConfiguration(variable);
    if (!configuration) {
      return;
    }
    Object.assign(variableForm, {
      name: variable.name,
      value: displayVariableValue(effectiveVariableValue(configuration)),
      description: configuration.description,
      secret: configuration.secret,
      stageId: variable.stage_binding?.stage_id || '',
      stageName: variable.stage_binding?.stage_name || '',
    });
    editingVariableName.value = variable.name;
    overridingVariableName.value = '';
    variableOriginalHint.value = formatOriginalHint(variable);
    variableError.value = '';
    variableOpen.value = true;
  }

  function openOverrideVariableDialog(variable: VariableResp) {
    if (
      variable.scope !== 'stage' ||
      !variable.stage_binding ||
      variable.configuration?.editable ||
      variable.stage_override?.editable
    ) {
      return;
    }
    const configuration = activeVariableConfiguration(variable);
    Object.assign(variableForm, {
      name: variable.name,
      value: displayVariableValue(effectiveVariableValue(configuration)),
      description: configuration?.description || '',
      secret: configuration?.secret || false,
      stageId: variable.stage_binding.stage_id,
      stageName: variable.stage_binding.stage_name,
    });
    editingVariableName.value = '';
    overridingVariableName.value = variable.name;
    variableOriginalHint.value = formatOriginalHint(variable);
    variableError.value = '';
    variableOpen.value = true;
  }

  async function saveVariable() {
    const name = variableForm.name.trim();
    variableError.value = !name
      ? '请输入变量名'
      : !editingVariableName.value &&
          !overridingVariableName.value &&
          pipelineCustomVariables.value.some(
            (variable) => variable.name === name && variable.stage_id === variableForm.stageId
          )
        ? '变量名已存在'
        : '';
    if (variableError.value) {
      return;
    }
    const variable: VariableDeclarationReq = {
      name,
      description: variableForm.description.trim(),
      default: undefined,
      value: variableForm.value,
      secret: variableForm.secret,
      source: 'pipeline_custom',
      editable: true,
      stage_id: variableForm.stageId,
    };
    try {
      await executeSave(async () => {
        pipeline.value = await pipelineApi.update(selectedProjectId(), pipelineId.value, {
          variable_declarations: { items: pipelineVariableRequestsWith(variable) },
        });
        variableOpen.value = false;
        toast.success(
          editingVariableName.value
            ? '变量已更新'
            : overridingVariableName.value
              ? '变量已覆盖'
              : '变量已添加'
        );
      });
    } catch (reason) {
      variableError.value = reason instanceof Error ? reason.message : '保存变量失败';
    }
  }

  async function deleteVariable(variable: VariableResp) {
    try {
      await executeSave(async () => {
        pipeline.value = await pipelineApi.update(selectedProjectId(), pipelineId.value, {
          variable_declarations: {
            items: pipelineVariableRequestsWith(undefined, variableScopeKey(variable)),
          },
        });
        toast.success('变量已重置');
      });
    } catch (reason) {
      toast.error(reason instanceof Error ? reason.message : '重置变量失败');
    }
  }

  function openStageDialog(stage?: PipelineStageNodeResp) {
    editingStage.value = stage;
    Object.assign(
      stageForm,
      stage
        ? {
            source_template_stage_id: stage.source_template_stage_id,
            name: stage.name,
            depends_on: [...stage.depends_on],
            sort_order: stage.sort_order,
            description: stage.description,
          }
        : {
            source_template_stage_id: '',
            name: '',
            depends_on: [],
            sort_order: (orderedStages.value.at(-1)?.sort_order || 0) + 1,
            description: '',
          }
    );
    stageError.value = '';
    stageOpen.value = true;
  }

  function openArchiveDialog(output: ImageOutput) {
    editingImageOutput.value = output;
    archiveForm.registry_id = output.artifact.registry_id ?? '';
    archiveForm.image_name = output.artifact.image_name ?? '';
    archiveErrors.registry_id = '';
    archiveErrors.image_name = '';
    archiveRegistries.value = [];
    registryLoadError.value = '';
    archiveSubmitError.value = '';
    archiveOpen.value = true;
    void loadArchiveRegistries();
  }

  async function loadArchiveRegistries() {
    const requestId = ++archiveRegistryLoadId;
    registriesLoading.value = true;
    try {
      const projectId = selectedProjectId();
      const registries: ArtifactRegistryResp[] = [];
      for (let page = 1; ; page += 1) {
        const result = await artifactRegistryApi.list(projectId, {
          page,
          per_page: 100,
          search: '',
        });
        if (requestId !== archiveRegistryLoadId || projectId !== projectStore.activeProjectId) {
          return;
        }
        registries.push(...result.items);
        if (page >= result.pages) {
          break;
        }
      }
      archiveRegistries.value = registries;
    } catch (reason) {
      if (requestId === archiveRegistryLoadId) {
        registryLoadError.value = reason instanceof Error ? reason.message : '加载制品仓库失败';
      }
    } finally {
      if (requestId === archiveRegistryLoadId) {
        registriesLoading.value = false;
      }
    }
  }

  async function saveImagePush() {
    const output = editingImageOutput.value;
    if (!output || registriesLoading.value || registryLoadError.value || saving.value) {
      return;
    }
    archiveSubmitError.value = '';
    const imageName = archiveForm.image_name.trim();
    archiveErrors.registry_id = archiveForm.registry_id ? '' : '请选择制品仓库';
    archiveErrors.image_name = archiveImageNameError(imageName);
    if (archiveErrors.registry_id || archiveErrors.image_name) {
      return;
    }
    await updateImagePush(output, { registry_id: archiveForm.registry_id, image_name: imageName });
  }

  async function updateImagePush(
    output: ImageOutput,
    binding?: Pick<ArtifactArchiveBindingReq, 'registry_id' | 'image_name'>
  ) {
    if (saving.value) {
      return;
    }
    const { stage, artifact } = output;
    try {
      await executeSave(async () => {
        pipeline.value = await pipelineApi.updateStage(
          selectedProjectId(),
          pipelineId.value,
          stage.id,
          {
            archive_bindings: stageArchiveBindings(stage.artifacts, artifact.name, binding),
          }
        );
        archiveOpen.value = false;
        toast.success(binding ? '镜像推送配置已保存' : '镜像推送配置已清除');
      });
    } catch (reason) {
      const message = reason instanceof Error ? reason.message : '更新镜像推送配置失败';
      if (binding) {
        archiveSubmitError.value = message;
      } else {
        toast.error(message);
      }
    }
  }

  async function openTemplateUpdate() {
    if (!editingStage.value) {
      return;
    }
    templateUpdateOpen.value = true;
    templateUpdateLoading.value = true;
    templateUpdatePreview.value = undefined;
    try {
      const preview = await pipelineApi.previewStageTemplateUpdate(
        selectedProjectId(),
        pipelineId.value,
        editingStage.value.id
      );
      if (!preview.available) {
        templateUpdateOpen.value = false;
        toast.error('阶段模板没有可用更新');
        await fetchPipeline();
        return;
      }
      templateUpdatePreview.value = preview;
    } catch (reason) {
      templateUpdateOpen.value = false;
      toast.error(reason instanceof Error ? reason.message : '加载模板更新失败');
    } finally {
      templateUpdateLoading.value = false;
    }
  }

  function templateUpdateFieldLabel(field: string) {
    return (
      {
        name: '来源名称',
        image: '执行镜像',
        script: '脚本',
        description: '模板说明',
        artifacts: '制品声明',
      }[field] || field
    );
  }

  async function applyTemplateUpdate() {
    const preview = templateUpdatePreview.value;
    const stage = editingStage.value;
    if (!preview || !stage) {
      return;
    }
    try {
      await executeSave(async () => {
        pipeline.value = await pipelineApi.updateStageTemplate(
          selectedProjectId(),
          pipelineId.value,
          stage.id,
          {
            expected_source_template_stage_version: preview.expected_source_template_stage_version,
            target_template_stage_version: preview.target_template_stage_version,
          }
        );
        templateUpdateOpen.value = false;
        stageOpen.value = false;
        toast.success('阶段已更新至模板版本');
      });
    } catch (reason) {
      toast.error(reason instanceof Error ? reason.message : '更新阶段模板失败');
      await fetchPipeline();
    }
  }

  async function updateOutdatedStages() {
    const stages = [...outdatedStages.value];
    if (stages.length === 0) {
      return;
    }

    let skippedCount = 0;
    updatingStages.value = true;
    updatedStageCount.value = 0;
    stagesToUpdateCount.value = stages.length;
    try {
      await executeSave(async () => {
        for (const stage of stages) {
          const preview = await pipelineApi.previewStageTemplateUpdate(
            selectedProjectId(),
            pipelineId.value,
            stage.id
          );
          if (!preview.available) {
            skippedCount += 1;
            updatedStageCount.value += 1;
            continue;
          }
          pipeline.value = await pipelineApi.updateStageTemplate(
            selectedProjectId(),
            pipelineId.value,
            stage.id,
            {
              expected_source_template_stage_version:
                preview.expected_source_template_stage_version,
              target_template_stage_version: preview.target_template_stage_version,
            }
          );
          updatedStageCount.value += 1;
        }
      });
      const updatedCount = stages.length - skippedCount;
      toast.success(
        skippedCount > 0
          ? `已更新 ${updatedCount} 个构建阶段，${skippedCount} 个当前不可更新`
          : `已更新 ${updatedCount} 个构建阶段`
      );
    } catch (reason) {
      const completedCount = updatedStageCount.value - skippedCount;
      toast.error(
        `${reason instanceof Error ? reason.message : '更新构建阶段失败'}${
          completedCount > 0 ? `，已更新 ${completedCount} 个构建阶段` : ''
        }`
      );
    } finally {
      updatingStages.value = false;
      updatedStageCount.value = 0;
      stagesToUpdateCount.value = 0;
      await fetchPipeline();
    }
  }

  async function saveStage() {
    stageError.value =
      !editingStage.value && !stageForm.source_template_stage_id
        ? '请选择阶段'
        : !stageForm.name.trim()
          ? '请输入阶段名称'
          : '';
    if (stageError.value) {
      return;
    }
    const payload = {
      name: stageForm.name.trim(),
      depends_on: [...stageForm.depends_on],
      sort_order: stageForm.sort_order,
      description: stageForm.description,
    };
    try {
      await executeSave(async () => {
        if (editingStage.value) {
          pipeline.value = await pipelineApi.updateStage(
            selectedProjectId(),
            pipelineId.value,
            editingStage.value.id,
            {
              name: payload.name,
              depends_on: { items: payload.depends_on },
              sort_order: payload.sort_order,
              description: payload.description,
            }
          );
        } else {
          pipeline.value = await pipelineApi.importStage(selectedProjectId(), pipelineId.value, {
            source_template_stage_id: stageForm.source_template_stage_id,
            name: payload.name,
            description: payload.description,
            depends_on: payload.depends_on,
            sort_order: payload.sort_order,
          });
        }
        stageOpen.value = false;
        toast.success('阶段已保存');
      });
    } catch (reason) {
      stageError.value = reason instanceof Error ? reason.message : '保存阶段失败';
    }
  }

  async function removeStage(stage: PipelineStageNodeResp) {
    try {
      await executeSave(async () => {
        pipeline.value = await pipelineApi.deleteStage(
          selectedProjectId(),
          pipelineId.value,
          stage.id
        );
        toast.success('阶段已删除');
      });
    } catch (reason) {
      toast.error(reason instanceof Error ? reason.message : '删除阶段失败');
    }
  }

  let runDialogRequest = 0;

  async function openRunDialog() {
    const repositoryId = pipeline.value?.repository_id;
    if (!repositoryId) {
      return;
    }

    const request = ++runDialogRequest;
    runForm.repositoryRef = '';
    runFieldError.value = '';
    runLoadError.value = '';
    runError.value = '';
    runLoading.value = true;
    runOpen.value = true;
    try {
      const repository = await repositoryApi.get(selectedProjectId(), repositoryId);
      if (request !== runDialogRequest) {
        return;
      }
      const repositoryRef = repository.variables.find(
        (variable) => variable.name === 'repository_ref'
      );
      runForm.repositoryRef = displayVariableValue(
        effectiveVariableValue(repositoryRef?.configuration)
      );
    } catch (reason) {
      if (request === runDialogRequest) {
        runLoadError.value = reason instanceof Error ? reason.message : '加载仓库分支失败';
      }
    } finally {
      if (request === runDialogRequest) {
        runLoading.value = false;
      }
    }
  }

  async function runPipeline() {
    const repositoryRef = runForm.repositoryRef.trim();
    runFieldError.value = repositoryRef ? '' : '请输入分支或标签';
    runError.value = '';
    if (runLoading.value || runLoadError.value || runFieldError.value) {
      return;
    }
    try {
      await executeSave(async () => {
        const projectId = selectedProjectId();
        if (!(await ensureProjectExecutionReady(projectId, router, 'ci'))) {
          return;
        }
        const run = await pipelineRunApi.trigger(projectId, pipelineId.value, {
          repository_ref: repositoryRef,
        });
        runOpen.value = false;
        toast.success('流水线已触发');
        await router.push(`/pipeline-run/${run.id}`);
      });
    } catch (reason) {
      runError.value = reason instanceof Error ? reason.message : '触发流水线失败';
    }
  }

  function goToInstantiation() {
    router.push({ path: '/pipeline', query: { instantiate: pipelineId.value } });
  }

  async function deletePipeline() {
    deleteError.value = '';
    try {
      await executeSave(async () => {
        await pipelineApi.delete(selectedProjectId(), pipelineId.value);
        toast.success('流水线已删除');
        await router.push('/pipeline');
      });
    } catch (reason) {
      deleteError.value = reason instanceof Error ? reason.message : '删除流水线失败';
    }
  }

  watch(pipelineId, () => {
    archiveOpen.value = false;
    void fetchPipeline();
  });
  watch(
    archiveOpen,
    (open) => {
      if (!open) {
        archiveRegistryLoadId += 1;
        editingImageOutput.value = undefined;
        registriesLoading.value = false;
        archiveSubmitError.value = '';
      }
    },
    { flush: 'sync' }
  );
  watch(runOpen, (open) => {
    if (open) {
      return;
    }
    runDialogRequest += 1;
    runForm.repositoryRef = '';
    runFieldError.value = '';
    runLoadError.value = '';
    runError.value = '';
  });
  onMounted(fetchPipeline);
</script>
