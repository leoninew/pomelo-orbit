export const credentialTypeLabels = {
  git: '代码仓库',
  registry: '容器仓库',
} as const;
export type CredentialType = keyof typeof credentialTypeLabels;

export const credentialTypeOptions = Object.entries(credentialTypeLabels).map(([value, label]) => ({
  value,
  label,
}));

export const gitCredentialSubtypeLabels = {
  github_token: 'GitHub 访问令牌',
  gitee_token: 'Gitee 访问令牌',
  gitea_token: 'Gitea 访问令牌',
  git_ssh: 'Git SSH 私钥',
} as const;
export type GitCredentialSubtype = keyof typeof gitCredentialSubtypeLabels;

export const gitCredentialSubtypeOptions = Object.entries(gitCredentialSubtypeLabels).map(
  ([value, label]) => ({ value, label })
);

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

export function isCredentialType(type: string): type is CredentialType {
  return Object.prototype.hasOwnProperty.call(credentialTypeLabels, type);
}

export function isGitCredentialSubtype(subtype: string): subtype is GitCredentialSubtype {
  return Object.prototype.hasOwnProperty.call(gitCredentialSubtypeLabels, subtype);
}

export function credentialTypeLabel(type: string): string {
  return isCredentialType(type) ? credentialTypeLabels[type] : type;
}

export function credentialSubtypeLabel(type: string, subtype: string): string {
  if (type === 'registry') {
    return '-';
  }
  if (type === 'git') {
    return isGitCredentialSubtype(subtype) ? gitCredentialSubtypeLabels[subtype] : subtype || '-';
  }
  return subtype || '-';
}

export function defaultCredentialSubtype(type: CredentialType | ''): string {
  return type === 'git' ? 'github_token' : '';
}

export function normalizeCredentialSubtype(type: string, subtype: string): string {
  return type === 'registry' ? '' : subtype;
}

export function credentialSubtypeError(type: string, subtype: string): string {
  if (!isCredentialType(type)) {
    return '';
  }
  if (type === 'git') {
    return isGitCredentialSubtype(subtype) ? '' : '请选择凭据子类';
  }
  return subtype === '' ? '' : '容器仓库凭据不支持子类';
}

export function credentialDataPlaceholder(type: string, subtype = ''): string {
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
  return '输入凭据内容';
}

export function credentialDataError(type: string, data: string): string {
  if (!data.trim()) {
    return '请输入凭据内容';
  }
  if (type === 'registry') {
    const separator = data.indexOf(':');
    if (
      separator < 1 ||
      !data.slice(0, separator).trim() ||
      separator === data.length - 1 ||
      data.includes('\r') ||
      data.includes('\n') ||
      data.includes('\0')
    ) {
      return '请输入用户名:密码或访问令牌';
    }
  }
  return '';
}

export function validateCredentialForm(form: CredentialFormState): {
  valid: boolean;
  errors: CredentialFormErrors;
} {
  const typeError = isCredentialType(form.type) ? '' : '请选择凭据类型';
  const subtypeError = typeError ? '' : credentialSubtypeError(form.type, form.subtype);
  const errors: CredentialFormErrors = {
    name: form.name.trim() ? '' : '请输入凭据名称',
    type: typeError,
    subtype: subtypeError,
    data: credentialDataError(form.type, form.data),
  };
  return {
    valid: !errors.name && !errors.type && !errors.subtype && !errors.data,
    errors,
  };
}
