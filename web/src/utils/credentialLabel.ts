import i18n from '@/i18n';

export const GIT_CREDENTIAL_SUBTYPES = [
  'github_token',
  'gitee_token',
  'gitea_token',
  'git_ssh',
] as const;
export type GitCredentialSubtype = (typeof GIT_CREDENTIAL_SUBTYPES)[number];

export type TranslateFn = (key: string) => string;

const defaultTranslate: TranslateFn = (key) => i18n.global.t(key);

export const GIT_SUBTYPE_KEYS: Record<GitCredentialSubtype, string> = {
  github_token: 'credential.subtypes.github_token',
  gitee_token: 'credential.subtypes.gitee_token',
  gitea_token: 'credential.subtypes.gitea_token',
  git_ssh: 'credential.subtypes.git_ssh',
};

export function isGitCredentialSubtype(subtype: string): subtype is GitCredentialSubtype {
  return Object.prototype.hasOwnProperty.call(GIT_SUBTYPE_KEYS, subtype);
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
