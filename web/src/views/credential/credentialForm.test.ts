import { describe, expect, it } from 'vitest';
import i18n from '@/i18n';
import {
  credentialDataError,
  credentialDataPlaceholder,
  credentialSubtypeError,
  credentialSubtypeLabel,
  credentialTypeLabel,
  defaultCredentialSubtype,
  getCredentialTypeOptions,
  getGitCredentialSubtypeOptions,
  normalizeCredentialSubtype,
  parseCredentialImportJson,
  validateCredentialForm,
} from './credentialForm';

describe('credential two-level classification', () => {
  it('exposes separate type and git subtype options without legacy usage mapping', () => {
    expect(getCredentialTypeOptions().map((option) => option.value)).toEqual(['git', 'registry']);
    expect(getGitCredentialSubtypeOptions().map((option) => option.value)).toEqual([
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

  it('formats localized labels for type and 2-arg subtype calls', () => {
    expect(credentialTypeLabel('git')).toBe(i18n.global.t('credential.types.git'));
    expect(credentialTypeLabel('registry')).toBe(i18n.global.t('credential.types.registry'));
    expect(credentialSubtypeLabel('git', 'gitea_token')).toBe(
      i18n.global.t('credential.subtypes.gitea_token')
    );
    expect(credentialSubtypeLabel('registry', '')).toBe('-');
  });
});

describe('credential data and unified form validation', () => {
  it('provides placeholders by credential type and subtype', () => {
    expect(credentialDataPlaceholder('registry')).toBe('username:password');
    expect(credentialDataPlaceholder('git', 'gitea_token')).toBe('your_username:your_gitea_token');
    expect(credentialDataPlaceholder('')).toBe(i18n.global.t('credential.placeholders.data'));
  });

  it('validates create/import inputs including registry, gitee/gitea username:token, and control chars', () => {
    expect(credentialSubtypeError('git', 'git_ssh')).toBe('');
    expect(credentialSubtypeError('registry', '')).toBe('');
    expect(credentialSubtypeError('registry', 'github_token')).toBe(
      i18n.global.t('credential.validation.registrySubtypeUnsupported')
    );

    expect(credentialDataError('registry', 'user:token:suffix')).toBe('');
    expect(credentialDataError('registry', 'missing-colon')).toBe(
      i18n.global.t('credential.validation.registryDataInvalid')
    );
    expect(credentialDataError('registry', 'user:pass\n')).toBe(
      i18n.global.t('credential.validation.registryDataInvalid')
    );

    expect(credentialDataError('git', 'user:token', 'gitee_token')).toBe('');
    expect(credentialDataError('git', 'bare-token', 'gitee_token')).toBe(
      i18n.global.t('credential.validation.usernameTokenInvalid')
    );
    expect(credentialDataError('git', 'bare-token', 'gitea_token')).toBe(
      i18n.global.t('credential.validation.usernameTokenInvalid')
    );
    expect(credentialDataError('git', 'ghp_abc\n', 'github_token')).toBe(
      i18n.global.t('credential.validation.tokenControlCharsInvalid')
    );
    expect(credentialDataError('git', '-----BEGIN KEY-----\nline2', 'git_ssh')).toBe('');
    expect(credentialDataError('git', 'bad\0key', 'git_ssh')).toBe(
      i18n.global.t('credential.validation.sshDataInvalid')
    );
  });

  it('supports empty-means-keep in edit mode while rejecting whitespace-only edits', () => {
    const kept = validateCredentialForm(
      { name: 'my-cred', type: 'registry', subtype: '', data: '' },
      { isEdit: true }
    );
    expect(kept.valid).toBe(true);

    const whitespaceEdit = validateCredentialForm(
      { name: 'my-cred', type: 'registry', subtype: '', data: '   ' },
      { isEdit: true }
    );
    expect(whitespaceEdit.valid).toBe(false);
    expect(whitespaceEdit.errors.data).toBe(i18n.global.t('credential.validation.dataRequired'));

    const invalidName = validateCredentialForm({
      name: 'a'.repeat(256),
      type: 'invalid',
      subtype: '',
      data: '   ',
    });
    expect(invalidName.valid).toBe(false);
    expect(invalidName.errors.name).toBe(i18n.global.t('credential.validation.nameTooLong'));
    expect(invalidName.errors.type).toBe(i18n.global.t('credential.validation.typeRequired'));
    expect(invalidName.errors.data).toBe(i18n.global.t('credential.validation.dataRequired'));
  });

  it('validates imported JSON structure and string field types', () => {
    expect(parseCredentialImportJson('{invalid')).toEqual({ ok: false, reason: 'invalid_json' });
    expect(parseCredentialImportJson('[]')).toEqual({ ok: false, reason: 'invalid_fields' });
    expect(parseCredentialImportJson('{"name":"x"}')).toEqual({
      ok: false,
      reason: 'missing_version',
    });
    expect(parseCredentialImportJson('{"version":"2.0","data":123}')).toEqual({
      ok: false,
      reason: 'invalid_fields',
    });
    expect(
      parseCredentialImportJson(
        JSON.stringify({
          version: '2.0',
          name: 'demo',
          type: 'registry',
          subtype: '',
          data: 'user:pass',
        })
      )
    ).toEqual({
      ok: true,
      value: {
        version: '2.0',
        name: 'demo',
        type: 'registry',
        subtype: '',
        data: 'user:pass',
      },
    });
  });
});
