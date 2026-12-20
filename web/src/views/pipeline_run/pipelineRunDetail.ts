import type { RunArchiveTargetResp } from '@/gen/proto/orbit/v1/pipeline_run/pipeline_run';
import type { PipelineStageRunResp } from '@/gen/proto/orbit/v1/pipeline_run/pipeline_stage_run';
import type { SnapshotStageResp } from '@/gen/proto/orbit/v1/pipeline/snapshot';
import { ApiError } from '@/utils/api-error';

export function isTerminalPipelineRunPollError(error: unknown): boolean {
  if (error instanceof ApiError) {
    return error.status === 401 || error.status === 403 || error.status === 404;
  }
  if (typeof error === 'object' && error !== null && 'status' in error) {
    const status = (error as { status?: unknown }).status;
    return status === 401 || status === 403 || status === 404;
  }
  return false;
}

export function buildStageRunMap(
  stageRuns: PipelineStageRunResp[]
): Record<string, PipelineStageRunResp> {
  const map: Record<string, PipelineStageRunResp> = {};
  for (const stageRun of stageRuns) {
    map[stageRun.stage_id] = stageRun;
  }
  return map;
}

export function buildSnapshotStageMap(
  stages: SnapshotStageResp[]
): Record<string, SnapshotStageResp> {
  const map: Record<string, SnapshotStageResp> = {};
  for (const stage of stages) {
    map[stage.id] = stage;
  }
  return map;
}

export function groupArchiveTargetsByStage(
  targets: RunArchiveTargetResp[]
): Map<string, RunArchiveTargetResp[]> {
  const targetsByStage = new Map<string, RunArchiveTargetResp[]>();
  for (const target of targets) {
    const existing = targetsByStage.get(target.stage_id);
    if (existing) {
      existing.push(target);
    } else {
      targetsByStage.set(target.stage_id, [target]);
    }
  }
  return targetsByStage;
}

export function filterSnapshotStages(
  stages: SnapshotStageResp[],
  search: string
): SnapshotStageResp[] {
  const keyword = search.trim().toLowerCase();
  if (!keyword) {
    return stages;
  }
  return stages.filter(
    (stage) =>
      stage.name.toLowerCase().includes(keyword) || stage.image.toLowerCase().includes(keyword)
  );
}
