export const PASSWORD_MIN_LENGTH = 6;
export const PASSWORD_MAX_LENGTH = 36;

export type PasswordChangeField = 'old_password' | 'new_password' | 'confirm_password';
export type PasswordChangeInput = Record<PasswordChangeField, string>;
export type PasswordChangeErrors = Record<PasswordChangeField, string>;

export function emptyPasswordChangeInput(): PasswordChangeInput {
  return {
    old_password: '',
    new_password: '',
    confirm_password: '',
  };
}

export function emptyPasswordChangeErrors(): PasswordChangeErrors {
  return {
    old_password: '',
    new_password: '',
    confirm_password: '',
  };
}

export function hasPasswordChangeErrors(errors: PasswordChangeErrors): boolean {
  return Object.values(errors).some(Boolean);
}

export function isAbortError(error: unknown): boolean {
  if (error instanceof DOMException && error.name === 'AbortError') {
    return true;
  }
  if (!error || typeof error !== 'object') {
    return false;
  }
  const code = (error as { code?: unknown }).code;
  return code === 'ERR_CANCELED' || code === 'request_aborted';
}

export function validatePasswordChangeForm(
  form: PasswordChangeInput,
  t: (key: string) => string = (key) => key
): PasswordChangeErrors {
  const errors = emptyPasswordChangeErrors();

  if (form.old_password.length === 0) {
    errors.old_password = t('settings.passwordDialog.oldPasswordRequired');
  }

  const newPassword = form.new_password;
  if (newPassword.length === 0) {
    errors.new_password = t('settings.passwordDialog.newPasswordRequired');
  } else if (newPassword.trim().length === 0) {
    errors.new_password = t('settings.passwordDialog.newPasswordBlank');
  } else if (newPassword.length < PASSWORD_MIN_LENGTH) {
    errors.new_password = t('settings.passwordDialog.newPasswordTooShort');
  } else if (newPassword.length > PASSWORD_MAX_LENGTH) {
    errors.new_password = t('settings.passwordDialog.newPasswordTooLong');
  }

  if (form.confirm_password.length === 0) {
    errors.confirm_password = t('settings.passwordDialog.confirmPasswordRequired');
  } else if (form.confirm_password !== newPassword) {
    errors.confirm_password = t('settings.passwordDialog.passwordMismatch');
  }

  return errors;
}
