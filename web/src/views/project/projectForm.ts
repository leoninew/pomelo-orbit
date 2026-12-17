import type { ProjectMemberResp } from '@/gen/proto/orbit/v1/project/project';

export const PROJECT_CODE_PATTERN = /^[a-z][a-z0-9+.-]{0,31}$/;
export const PROJECT_NAME_MAX_LENGTH = 100;

export function validateProjectName(name: string, requiredMessage: string): string {
  return name.trim() ? '' : requiredMessage;
}

export function validateProjectCode(code: string, invalidMessage: string): string {
  return PROJECT_CODE_PATTERN.test(code.trim()) ? '' : invalidMessage;
}

export function isJsonHandoverFile(file: File): boolean {
  const name = file.name.trim().toLowerCase();
  return file.type === 'application/json' || name.endsWith('.json');
}

export function formatHandoverFileSize(bytes: number): string {
  const units = ['B', 'KB', 'MB', 'GB'];
  let value = bytes;
  let unitIndex = 0;
  while (value >= 1024 && unitIndex < units.length - 1) {
    value /= 1024;
    unitIndex += 1;
  }
  return `${value.toFixed(value >= 10 || unitIndex === 0 ? 0 : 1)} ${units[unitIndex]}`;
}

export function filterProjectMembers(
  members: ProjectMemberResp[],
  keyword: string
): ProjectMemberResp[] {
  const normalized = keyword.trim().toLowerCase();
  if (!normalized) {
    return members;
  }
  return members.filter(
    (member) =>
      member.username.toLowerCase().includes(normalized) ||
      (member.email || '').toLowerCase().includes(normalized)
  );
}
