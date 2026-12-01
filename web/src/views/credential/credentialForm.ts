export const credentialUsageLabels = { git: '代码仓库', registry: '镜像仓库' } as const;
export type CredentialUsage = keyof typeof credentialUsageLabels;

export const credentialUsageOptions = Object.entries(credentialUsageLabels).map(
  ([value, label]) => ({ value, label })
);

const credentialTypes = {
  github_token: { usage: 'git', label: 'GitHub 访问令牌' },
  gitee_token: { usage: 'git', label: 'Gitee 访问令牌' },
  gitea_token: { usage: 'git', label: 'Gitea 访问令牌' },
  git_ssh: { usage: 'git', label: 'Git SSH 私钥' },
  registry_token: { usage: 'registry', label: '用户名与密码或令牌' },
} as const;

export function isCredentialType(type: string) {
  return Object.keys(credentialTypes).includes(type);
}

export function credentialTypeInfo(type: string) {
  return credentialTypes[type as keyof typeof credentialTypes];
}

export function credentialTypeOptions(usage: CredentialUsage | '' = '') {
  return Object.entries(credentialTypes)
    .filter(([, item]) => !usage || item.usage === usage)
    .map(([value, item]) => ({
      value,
      label: usage ? item.label : `${credentialUsageLabels[item.usage]} · ${item.label}`,
    }));
}

export function defaultCredentialType(usage: CredentialUsage | ''): string {
  if (usage === 'git') {
    return 'github_token';
  }
  if (usage === 'registry') {
    return 'registry_token';
  }
  return '';
}

export function credentialDataPlaceholder(type: string): string {
  if (type === 'git_ssh') {
    return '-----BEGIN OPENSSH PRIVATE KEY-----\n...';
  }
  if (type === 'github_token') {
    return 'ghp_xxxxxxxxxxxxxxxxxxxx';
  }
  if (type === 'gitee_token') {
    return 'your_username:your_gitee_token';
  }
  if (type === 'gitea_token') {
    return 'your_username:your_gitea_token';
  }
  if (type === 'registry_token') {
    return 'username:password';
  }
  return '输入凭据内容';
}

export function credentialDataError(type: string, data: string): string {
  if (!data.trim()) {
    return '请输入凭据内容';
  }
  if (type === 'registry_token') {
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
