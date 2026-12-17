import type { CredentialImportReq } from '@/gen/proto/orbit/v1/credential/credential';
import i18n from '@/i18n';

export const CREDENTIAL_TYPES = ['git', 'registry'] as const;
export type CredentialType = (typeof CREDENTIAL_TYPES)[number];

export const GIT_CREDENTIAL_SUBTYPES = [
  'github_token',
  'gitee_token',
  'gitea_token',
  'git_ssh',
] as const;
export type GitCredentialSubtype = (typeof GIT_CREDENTIAL_SUBTYPES)[number];

export type TranslateFn = (key: string) => string;

const defaultTranslate: TranslateFn = (key) => i18n.global.t(key);

const CREDENTIAL_TYPE_KEYS: Record<CredentialType, string> = {
  git: 'credential.types.git',
  registry: 'credential.types.registry',
};

const GIT_SUBTYPE_KEYS: Record<GitCredentialSubtype, string> = {
  github_token: 'credential.subtypes.github_token',
  gitee_token: 'credential.subtypes.gitee_token',
  gitea_token: 'credential.subtypes.gitea_token',
  git_ssh: 'credential.subtypes.git_ssh',
};

export interface CredentialFormState {
  name: string;
  type: string;
  subtype: string;
  data: string;
}

export interface CredentialFormErrors {
  name: string;
  type: string;
  subtype: string;
  data: string;
}

export function isAbortError(error: unknown): boolean {
  if (!error || typeof error !== 'object') {
    return false;
  }
  const maybeError = error as { code?: unknown; name?: unknown };
  return maybeError.code === 'ERR_CANCELED' || maybeError.name === 'AbortError';
}

export function isCredentialType(type: string): type is CredentialType {
  return Object.prototype.hasOwnProperty.call(CREDENTIAL_TYPE_KEYS, type);
}

export function isGitCredentialSubtype(subtype: string): subtype is GitCredentialSubtype {
  return Object.prototype.hasOwnProperty.call(GIT_SUBTYPE_KEYS, subtype);
}

export function getCredentialTypeOptions(t: TranslateFn = defaultTranslate) {
  return CREDENTIAL_TYPES.map((value) => ({
    value,
    label: t(CREDENTIAL_TYPE_KEYS[value]),
  }));
}

export function getGitCredentialSubtypeOptions(t: TranslateFn = defaultTranslate) {
  return GIT_CREDENTIAL_SUBTYPES.map((value) => ({
    value,
    label: t(GIT_SUBTYPE_KEYS[value]),
  }));
}

export function credentialTypeLabel(type: string, t: TranslateFn = defaultTranslate): string {
  return isCredentialType(type) ? t(CREDENTIAL_TYPE_KEYS[type]) : type;
}

export function credentialSubtypeLabel(
  type: string,
  subtype: string,
  t: TranslateFn = defaultTranslate
): string {
  if (type === 'registry') {
    return '-';
  }
  if (type === 'git') {
    return isGitCredentialSubtype(subtype) ? t(GIT_SUBTYPE_KEYS[subtype]) : subtype || '-';
  }
  return subtype || '-';
}

export function defaultCredentialSubtype(type: CredentialType | ''): string {
  return type === 'git' ? 'github_token' : '';
}

export function normalizeCredentialSubtype(type: string, subtype: string): string {
  return type === 'registry' ? '' : subtype;
}

export function credentialSubtypeError(
  type: string,
  subtype: string,
  t: TranslateFn = defaultTranslate
): string {
  if (!isCredentialType(type)) {
    return '';
  }
  if (type === 'git') {
    return isGitCredentialSubtype(subtype) ? '' : t('credential.validation.subtypeRequired');
  }
  return subtype === '' ? '' : t('credential.validation.registrySubtypeUnsupported');
}

export function credentialDataPlaceholder(
  type: string,
  subtype = '',
  t: TranslateFn = defaultTranslate
): string {
  if (type === 'registry') {
    return 'username:password';
  }
  if (type === 'git') {
    if (subtype === 'git_ssh') {
      return '-----BEGIN OPENSSH PRIVATE KEY-----\n...';
    }
    if (subtype === 'github_token') {
      return 'ghp_xxxxxxxxxxxxxxxxxxxx';
    }
    if (subtype === 'gitee_token') {
      return 'your_username:your_gitee_token';
    }
    if (subtype === 'gitea_token') {
      return 'your_username:your_gitea_token';
    }
  }
  return t('credential.placeholders.data');
}

function hasTokenControlChars(value: string): boolean {
  return value.includes('\r') || value.includes('\n') || value.includes('\0');
}

function isValidUsernameSecretPair(value: string): boolean {
  const separator = value.indexOf(':');
  return (
    separator >= 1 &&
    Boolean(value.slice(0, separator).trim()) &&
    separator < value.length - 1 &&
    Boolean(value.slice(separator + 1).trim()) &&
    !hasTokenControlChars(value)
  );
}

export function credentialDataError(
  type: string,
  data: string,
  subtype = '',
  options: { optional?: boolean } = {},
  t: TranslateFn = defaultTranslate
): string {
  if (options.optional && data === '') {
    return '';
  }
  if (!data.trim()) {
    return t('credential.validation.dataRequired');
  }
  if (type === 'registry') {
    if (!isValidUsernameSecretPair(data)) {
      return t('credential.validation.registryDataInvalid');
    }
    return '';
  }
  if (type === 'git') {
    if (subtype === 'git_ssh') {
      return data.includes('\0') ? t('credential.validation.sshDataInvalid') : '';
    }
    if (subtype === 'gitee_token' || subtype === 'gitea_token') {
      return isValidUsernameSecretPair(data) ? '' : t('credential.validation.usernameTokenInvalid');
    }
    if (hasTokenControlChars(data)) {
      return t('credential.validation.tokenControlCharsInvalid');
    }
  }
  return '';
}

export function validateCredentialForm(
  form: CredentialFormState,
  options: { isEdit?: boolean } = {},
  t: TranslateFn = defaultTranslate
): {
  valid: boolean;
  errors: CredentialFormErrors;
} {
  const trimmedName = form.name.trim();
  const nameError = !trimmedName
    ? t('credential.validation.nameRequired')
    : trimmedName.length > 255
      ? t('credential.validation.nameTooLong')
      : '';

  if (options.isEdit) {
    const errors: CredentialFormErrors = {
      name: nameError,
      type: '',
      subtype: '',
      data: credentialDataError(form.type, form.data, form.subtype, { optional: true }, t),
    };
    return {
      valid: !errors.name && !errors.data,
      errors,
    };
  }

  const typeError = isCredentialType(form.type) ? '' : t('credential.validation.typeRequired');
  const subtypeError = typeError ? '' : credentialSubtypeError(form.type, form.subtype, t);
  const errors: CredentialFormErrors = {
    name: nameError,
    type: typeError,
    subtype: subtypeError,
    data: credentialDataError(form.type, form.data, form.subtype, { optional: false }, t),
  };
  return {
    valid: !errors.name && !errors.type && !errors.subtype && !errors.data,
    errors,
  };
}

export type CredentialImportParseResult =
  | { ok: true; value: CredentialImportReq }
  | { ok: false; reason: 'invalid_json' | 'missing_version' | 'invalid_fields' };

export function parseCredentialImportJson(text: string): CredentialImportParseResult {
  let parsed: unknown;
  try {
    parsed = JSON.parse(text);
  } catch {
    return { ok: false, reason: 'invalid_json' };
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    return { ok: false, reason: 'invalid_fields' };
  }
  const record = parsed as Record<string, unknown>;
  const version = record.version;
  if (typeof version !== 'string' || !version.trim()) {
    return { ok: false, reason: 'missing_version' };
  }
  const optionalKeys = ['name', 'type', 'subtype', 'data'] as const;
  for (const key of optionalKeys) {
    const value = record[key];
    if (value !== undefined && typeof value !== 'string') {
      return { ok: false, reason: 'invalid_fields' };
    }
  }
  return {
    ok: true,
    value: {
      version: version.trim(),
      name: (record.name as string | undefined) ?? '',
      type: (record.type as string | undefined) ?? '',
      subtype: (record.subtype as string | undefined) ?? '',
      data: (record.data as string | undefined) ?? '',
    },
  };
}
