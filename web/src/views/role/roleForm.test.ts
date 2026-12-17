import { describe, expect, it } from 'vitest';
import {
  isAbortError,
  ROLE_CODE_MAX_LENGTH,
  ROLE_DESCRIPTION_MAX_LENGTH,
  ROLE_NAME_MAX_LENGTH,
  runeLength,
  validateRoleForm,
} from './roleForm';

describe('validateRoleForm', () => {
  it('accepts valid trimmed input and drops empty description', () => {
    expect(
      validateRoleForm({
        code: '  release_admin-1  ',
        name: '  Release Admin  ',
        description: '   ',
      })
    ).toEqual({
      valid: true,
      errors: { code: '', name: '', description: '' },
      value: { code: 'release_admin-1', name: 'Release Admin', description: undefined },
    });
  });

  it('validates required fields and code character pattern', () => {
    expect(validateRoleForm({ code: '  ', name: '  ', description: '' })).toEqual({
      valid: false,
      errors: {
        code: 'roleManagement.codeRequired',
        name: 'roleManagement.nameRequired',
        description: '',
      },
      value: { code: '', name: '', description: undefined },
    });

    const invalidCode = validateRoleForm({ code: 'admin role!', name: 'Admin', description: '' });
    expect(invalidCode.valid).toBe(false);
    expect(invalidCode.errors.code).toBe('roleManagement.codeInvalid');
  });

  it('enforces rune length limits for code, name, and description', () => {
    const emoji = '🚀';
    expect(runeLength(emoji.repeat(10))).toBe(10);

    const exact = validateRoleForm({
      code: 'a'.repeat(ROLE_CODE_MAX_LENGTH),
      name: emoji.repeat(ROLE_NAME_MAX_LENGTH),
      description: emoji.repeat(ROLE_DESCRIPTION_MAX_LENGTH),
    });
    expect(exact.valid).toBe(true);

    const tooLong = validateRoleForm({
      code: 'a'.repeat(ROLE_CODE_MAX_LENGTH + 1),
      name: emoji.repeat(ROLE_NAME_MAX_LENGTH + 1),
      description: emoji.repeat(ROLE_DESCRIPTION_MAX_LENGTH + 1),
    });
    expect(tooLong.valid).toBe(false);
    expect(tooLong.errors).toEqual({
      code: 'roleManagement.codeTooLong',
      name: 'roleManagement.nameTooLong',
      description: 'roleManagement.descriptionTooLong',
    });
  });

  it('detects abort errors cleanly', () => {
    expect(isAbortError({ code: 'ERR_CANCELED' })).toBe(true);
    expect(isAbortError(new DOMException('aborted', 'AbortError'))).toBe(true);
    expect(isAbortError(new Error('other'))).toBe(false);
  });
});
