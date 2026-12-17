import { describe, expect, it } from 'vitest';
import {
  USER_EMAIL_MAX_LENGTH,
  USER_PASSWORD_MAX_LENGTH,
  USER_USERNAME_MAX_LENGTH,
  hasUserFormErrors,
  validateUserForm,
} from './userForm';

describe('validateUserForm', () => {
  it('allows emails up to 255 characters and rejects emails over 255 characters', () => {
    const longLocal = 'a'.repeat(60);
    const validEmail = `${longLocal}@example.com`;
    expect(validEmail.length).toBeGreaterThan(36);
    expect(validEmail.length).toBeLessThanOrEqual(USER_EMAIL_MAX_LENGTH);

    const validResult = validateUserForm(
      { username: 'alice', email: validEmail, password: 'password123', status: 'enabled' },
      { mode: 'create' }
    );
    expect(hasUserFormErrors(validResult)).toBe(false);

    const tooLongEmail = `${'a'.repeat(245)}@example.com`;
    expect(tooLongEmail.length).toBeGreaterThan(USER_EMAIL_MAX_LENGTH);
    const invalidResult = validateUserForm(
      { username: 'alice', email: tooLongEmail, password: 'password123', status: 'enabled' },
      { mode: 'create' }
    );
    expect(invalidResult.email).toBe('userManagement.emailTooLong');
  });

  it('enforces password 6..36 without trimming and rejects whitespace-only passwords', () => {
    // Whitespace-only 6+ chars rejected
    expect(
      validateUserForm(
        { username: 'alice', email: 'a@b.com', password: '        ', status: 'enabled' },
        { mode: 'create' }
      ).password
    ).toBe('userManagement.passwordBlank');

    // Leading/trailing spaces count toward password length (6 chars total: "  abcd")
    expect(
      validateUserForm(
        { username: 'alice', email: 'a@b.com', password: '  abcd', status: 'enabled' },
        { mode: 'create' }
      ).password
    ).toBe('');

    // Over 36 chars rejected in both create and edit
    const tooLong = 'p'.repeat(USER_PASSWORD_MAX_LENGTH + 1);
    expect(
      validateUserForm(
        { username: 'alice', email: 'a@b.com', password: tooLong, status: 'enabled' },
        { mode: 'edit' }
      ).password
    ).toBe('userManagement.passwordTooLong');

    // Empty password allowed in edit mode, rejected in create mode
    expect(
      validateUserForm(
        { username: 'alice', email: 'a@b.com', password: '', status: 'enabled' },
        { mode: 'edit' }
      ).password
    ).toBe('');
    expect(
      validateUserForm(
        { username: 'alice', email: 'a@b.com', password: '', status: 'enabled' },
        { mode: 'create' }
      ).password
    ).toBe('userManagement.passwordRequired');
  });

  it('validates username max length and edit status values', () => {
    const tooLongUser = 'u'.repeat(USER_USERNAME_MAX_LENGTH + 1);
    const errors = validateUserForm(
      { username: tooLongUser, email: 'a@b.com', password: '', status: 'unknown' },
      { mode: 'edit' }
    );
    expect(errors.username).toBe('userManagement.usernameTooLong');
    expect(errors.status).toBe('userManagement.statusRequired');
  });
});
