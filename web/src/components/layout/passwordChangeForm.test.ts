import { describe, expect, it } from 'vitest';
import {
  emptyPasswordChangeInput,
  hasPasswordChangeErrors,
  isAbortError,
  PASSWORD_MAX_LENGTH,
  validatePasswordChangeForm,
} from './passwordChangeForm';

describe('passwordChangeForm', () => {
  it('validates required fields and blank passwords without trimming', () => {
    const emptyErrors = validatePasswordChangeForm(emptyPasswordChangeInput());
    expect(emptyErrors).toEqual({
      old_password: 'settings.passwordDialog.oldPasswordRequired',
      new_password: 'settings.passwordDialog.newPasswordRequired',
      confirm_password: 'settings.passwordDialog.confirmPasswordRequired',
    });
    expect(hasPasswordChangeErrors(emptyErrors)).toBe(true);

    const blankErrors = validatePasswordChangeForm({
      old_password: 'old-password',
      new_password: '      ',
      confirm_password: '      ',
    });
    expect(blankErrors.new_password).toBe('settings.passwordDialog.newPasswordBlank');
    expect(blankErrors.confirm_password).toBe('');
  });

  it('enforces 6..36 length bounds and preserves surrounding spaces on valid passwords', () => {
    const tooShort = validatePasswordChangeForm({
      old_password: 'old-password',
      new_password: '12345',
      confirm_password: '12345',
    });
    expect(tooShort.new_password).toBe('settings.passwordDialog.newPasswordTooShort');

    const tooLongValue = 'a'.repeat(PASSWORD_MAX_LENGTH + 1);
    const tooLong = validatePasswordChangeForm({
      old_password: 'old-password',
      new_password: tooLongValue,
      confirm_password: tooLongValue,
    });
    expect(tooLong.new_password).toBe('settings.passwordDialog.newPasswordTooLong');

    const withSpaces = validatePasswordChangeForm({
      old_password: ' old ',
      new_password: ' abcd ',
      confirm_password: ' abcd ',
    });
    expect(hasPasswordChangeErrors(withSpaces)).toBe(false);

    const mismatched = validatePasswordChangeForm({
      old_password: 'old-password',
      new_password: ' abcd ',
      confirm_password: 'abcd',
    });
    expect(mismatched.confirm_password).toBe('settings.passwordDialog.passwordMismatch');
  });

  it('detects AbortError and canceled axios errors', () => {
    expect(isAbortError(new DOMException('aborted', 'AbortError'))).toBe(true);
    expect(isAbortError({ code: 'ERR_CANCELED' })).toBe(true);
    expect(isAbortError({ code: 'request_aborted' })).toBe(true);
    expect(isAbortError(new Error('network'))).toBe(false);
  });
});
