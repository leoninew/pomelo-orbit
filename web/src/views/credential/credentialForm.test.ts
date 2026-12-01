import { describe, expect, it } from 'vitest';
import {
  credentialDataError,
  credentialDataPlaceholder,
  credentialTypeInfo,
  credentialTypeOptions,
  defaultCredentialType,
} from './credentialForm';

describe('credential purpose', () => {
  it('offers only the authentication methods that match the selected purpose', () => {
    expect(credentialTypeOptions('git').map((option) => option.value)).toEqual([
      'github_token',
      'gitee_token',
      'gitea_token',
      'git_ssh',
    ]);
    expect(credentialTypeOptions('registry').map((option) => option.value)).toEqual([
      'registry_token',
    ]);
  });

  it('provides a default authentication method for each usage', () => {
    expect(defaultCredentialType('git')).toBe('github_token');
    expect(defaultCredentialType('registry')).toBe('registry_token');
    expect(defaultCredentialType('')).toBe('');
  });

  it('distinguishes Gitea source credentials from registry credentials', () => {
    expect(credentialTypeInfo('gitea_token')?.usage).toBe('git');
    expect(credentialTypeInfo('registry_token')?.usage).toBe('registry');
    expect(credentialTypeOptions().map((option) => option.label)).toEqual(
      expect.arrayContaining(['代码仓库 · Gitea 访问令牌', '镜像仓库 · 用户名与密码或令牌'])
    );
  });
});

describe('credential data validation', () => {
  it('requires registry login data and preserves colons in the secret', () => {
    expect(credentialDataError('registry_token', 'user:token:suffix')).toBe('');
    for (const data of ['bare-token', ' :token', 'user:', 'user:a\nb']) {
      expect(credentialDataError('registry_token', data)).not.toBe('');
    }
    expect(credentialDataError('github_token', 'bare-token')).toBe('');
  });

  it('requires non-blank credential content and provides type placeholders', () => {
    expect(credentialDataError('registry_token', '')).not.toBe('');
    expect(credentialDataError('github_token', '   ')).not.toBe('');
    expect(credentialDataPlaceholder('registry_token')).toBe('username:password');
    expect(credentialDataPlaceholder('')).toBe('输入凭据内容');
  });
});
