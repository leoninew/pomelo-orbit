import type { ConfigItemResp, ConfigUpdateItem } from '@/gen/proto/orbit/v1/settings/settings';

export interface SettingDraft {
  text: string;
  initialText: string;
  secret: boolean;
}

export type SettingFieldErrorKey = 'integerRequired' | 'booleanRequired' | 'durationInvalid';

const INTEGER_PATTERN = /^[+-]?\d+$/;
const GO_DURATION_PATTERN = /^[+-]?(?:0|(?:(?:\d+(?:\.\d*)?|\.\d+)(?:ns|us|µs|μs|ms|s|m|h))+)$/;

export function isAbortError(error: unknown): boolean {
  if (!error || typeof error !== 'object') {
    return false;
  }
  const maybeError = error as { code?: unknown; name?: unknown };
  return maybeError.code === 'ERR_CANCELED' || maybeError.name === 'AbortError';
}

export function isRevisionConflictError(error: unknown): boolean {
  if (!error || typeof error !== 'object') {
    return false;
  }
  const maybeError = error as { code?: unknown; status?: unknown };
  return maybeError.code === 'settings_revision_conflict' || maybeError.status === 409;
}

export function normalizeLineEndings(value: string): string {
  return value.replace(/\r\n?/g, '\n');
}

export function isValidGoDuration(value: string): boolean {
  const trimmed = value.trim();
  if (!trimmed) {
    return false;
  }
  return GO_DURATION_PATTERN.test(trimmed);
}

export function hasDisplayableSecret(value: unknown): boolean {
  if (value === null || value === undefined) {
    return false;
  }
  if (typeof value === 'string') {
    return value.length > 0;
  }
  if (Array.isArray(value)) {
    return value.length > 0;
  }
  return true;
}

export function displayConfigValue(value: unknown, unknownLabel: string): string {
  if (value === null || value === undefined) {
    return unknownLabel;
  }
  if (Array.isArray(value)) {
    return JSON.stringify(value);
  }
  return value === '' ? '""' : String(value);
}

export function createSettingDraft(item: ConfigItemResp): SettingDraft {
  if (item.secret) {
    return { text: '', initialText: '', secret: true };
  }
  const source = item.is_overridden ? item.override_value : (item.default ?? item.value);
  const text = Array.isArray(source) ? source.join('\n') : String(source ?? '');
  return { text, initialText: text, secret: false };
}

export function isDraftDirty(item: ConfigItemResp, draft: SettingDraft): boolean {
  if (item.secret || draft.secret) {
    return draft.text !== '';
  }
  if (item.type === 'string_list') {
    return normalizeLineEndings(draft.text) !== normalizeLineEndings(draft.initialText);
  }
  return draft.text !== draft.initialText;
}

export function parseSettingDraftValue(
  item: ConfigItemResp,
  draft: SettingDraft
): { ok: true; value: unknown } | { ok: false; errorKey: SettingFieldErrorKey } {
  if (item.type === 'boolean') {
    if (draft.text !== 'true' && draft.text !== 'false') {
      return { ok: false, errorKey: 'booleanRequired' };
    }
    return { ok: true, value: draft.text === 'true' };
  }
  if (item.type === 'integer') {
    const trimmed = draft.text.trim();
    if (!INTEGER_PATTERN.test(trimmed)) {
      return { ok: false, errorKey: 'integerRequired' };
    }
    const parsed = Number(trimmed);
    if (!Number.isSafeInteger(parsed)) {
      return { ok: false, errorKey: 'integerRequired' };
    }
    return { ok: true, value: parsed };
  }
  if (item.type === 'duration') {
    const trimmed = draft.text.trim();
    if (!isValidGoDuration(trimmed)) {
      return { ok: false, errorKey: 'durationInvalid' };
    }
    return { ok: true, value: trimmed };
  }
  if (item.type === 'string_list') {
    const normalized = normalizeLineEndings(draft.text);
    return { ok: true, value: normalized === '' ? [] : normalized.split('\n') };
  }
  return { ok: true, value: draft.text };
}

export function buildSettingsUpdatePayload(
  items: readonly ConfigItemResp[],
  drafts: Record<string, SettingDraft>,
  resetKeys: ReadonlySet<string>
): {
  updates: ConfigUpdateItem[];
  resetKeys: string[];
  fieldErrors: Record<string, SettingFieldErrorKey>;
} {
  const updates: ConfigUpdateItem[] = [];
  const fieldErrors: Record<string, SettingFieldErrorKey> = {};
  const validResetKeys: string[] = [];

  for (const item of items) {
    if (resetKeys.has(item.key)) {
      validResetKeys.push(item.key);
      continue;
    }
    const draft = drafts[item.key];
    if (!draft || !isDraftDirty(item, draft)) {
      continue;
    }
    const parsed = parseSettingDraftValue(item, draft);
    if (!parsed.ok) {
      fieldErrors[item.key] = parsed.errorKey;
      continue;
    }
    updates.push({ key: item.key, value: parsed.value });
  }

  return {
    updates,
    resetKeys: validResetKeys,
    fieldErrors,
  };
}
