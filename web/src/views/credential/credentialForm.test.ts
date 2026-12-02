import { describe, expect, it } from 'vitest';
import {
  credentialDataError,
  credentialDataPlaceholder,
  credentialSubtypeError,
  credentialSubtypeLabel,
  credentialTypeLabel,
  credentialTypeOptions,
  defaultCredentialSubtype,
  gitCredentialSubtypeOptions,
  normalizeCredentialSubtype,
  validateCredentialForm,
} from './credentialForm';

describe('credential two-level classification', () => {
  it('exposes separate type and git subtype options without legacy usage mapping', () => {
    expect(credentialTypeOptions.map((option) => option.value)).toEqual(['git', 'registry']);
    expect(gitCredentialSubtypeOptions.map((option) => option.value)).toEqual([
      'github_token',
      'gitee_token',
      'gitea_token',
      'git_ssh',
    ]);
  });

  it('defaults and normalizes subtype according to credential type', () => {
    expect(defaultCredentialSubtype('git')).toBe('github_token');
    expect(defaultCredentialSubtype('registry')).toBe('');
    expect(defaultCredentialSubtype('')).toBe('');
    expect(normalizeCredentialSubtype('registry', 'github_token')).toBe('');
    expect(normalizeCredentialSubtype('git', 'gitea_token')).toBe('gitea_token');
  });

  it('formats readable labels for type and subtype', () => {
    expect(credentialTypeLabel('git')).toBe('代码仓库');
    expect(credentialTypeLabel('registry')).toBe('容器仓库');
    expect(credentialSubtypeLabel('git', 'gitea_token')).toBe('Gitea 访问令牌');
    expect(credentialSubtypeLabel('registry', '')).toBe('-');
  });
});

describe('credential data and unified form validation', () => {
  it('provides placeholders by credential type and subtype', () => {
    expect(credentialDataPlaceholder('registry')).toBe('username:password');
    expect(credentialDataPlaceholder('git', 'gitea_token')).toBe('your_username:your_gitea_token');
    expect(credentialDataPlaceholder('')).toBe('输入凭据内容');
  });

  it('accepts valid credential data and unified create/import form inputs', () => {
    expect(credentialSubtypeError('git', 'git_ssh')).toBe('');
    expect(credentialSubtypeError('registry', '')).toBe('');
    expect(credentialDataError('registry', 'user:token:suffix')).toBe('');
    expect(credentialDataError('git', 'bare-token')).toBe('');
    expect(
      validateCredentialForm({
        name: 'my-git',
        type: 'git',
        subtype: 'github_token',
        data: 'ghp_token',
      }).valid
    ).toBe(true);
    expect(
      validateCredentialForm({
        name: 'my-registry',
        type: 'registry',
        subtype: '',
        data: 'user:pass',
      }).valid
    ).toBe(true);
  });
});
