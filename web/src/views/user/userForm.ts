export const USER_USERNAME_MAX_LENGTH = 50;
export const USER_EMAIL_MAX_LENGTH = 255;
export const USER_PASSWORD_MIN_LENGTH = 6;
export const USER_PASSWORD_MAX_LENGTH = 36;

export const USER_STATUS_VALUES = ['enabled', 'disabled'] as const;
export type UserStatusValue = (typeof USER_STATUS_VALUES)[number];

export type UserFormField = 'username' | 'email' | 'password' | 'status';
export type UserFormErrors = Record<UserFormField, string>;

export interface UserFormInput {
  username: string;
  email: string;
  password: string;
  status: string;
}

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export function emptyUserFormErrors(): UserFormErrors {
  return { username: '', email: '', password: '', status: '' };
}

export function hasUserFormErrors(errors: UserFormErrors): boolean {
  return Object.values(errors).some(Boolean);
}

export function isUserStatusValue(value: string): value is UserStatusValue {
  return value === 'enabled' || value === 'disabled';
}

export function userStatusLabelKey(status: string): string {
  return status === 'enabled' ? 'userManagement.statusEnabled' : 'userManagement.statusDisabled';
}

export function buildUserStatusOptions(t: (key: string) => string) {
  return [
    { value: 'enabled', label: t('userManagement.statusEnabled') },
    { value: 'disabled', label: t('userManagement.statusDisabled') },
  ];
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

export function validateUserForm(
  form: UserFormInput,
  options: { mode: 'create' | 'edit'; t?: (key: string) => string }
): UserFormErrors {
  const translate = options.t ?? ((key: string) => key);
  const errors = emptyUserFormErrors();

  const username = form.username.trim();
  if (!username) {
    errors.username = translate('userManagement.usernameRequired');
  } else if (Array.from(username).length > USER_USERNAME_MAX_LENGTH) {
    errors.username = translate('userManagement.usernameTooLong');
  }

  const email = form.email.trim();
  if (!email) {
    errors.email = translate('userManagement.emailRequired');
  } else if (email.length > USER_EMAIL_MAX_LENGTH) {
    errors.email = translate('userManagement.emailTooLong');
  } else if (!EMAIL_PATTERN.test(email)) {
    errors.email = translate('userManagement.emailInvalid');
  }

  const password = form.password;
  if (options.mode === 'create') {
    if (password.length === 0) {
      errors.password = translate('userManagement.passwordRequired');
    } else if (password.trim().length === 0) {
      errors.password = translate('userManagement.passwordBlank');
    } else if (password.length < USER_PASSWORD_MIN_LENGTH) {
      errors.password = translate('userManagement.passwordTooShort');
    } else if (password.length > USER_PASSWORD_MAX_LENGTH) {
      errors.password = translate('userManagement.passwordTooLong');
    }
  } else if (password.length > 0) {
    if (password.trim().length === 0) {
      errors.password = translate('userManagement.passwordBlank');
    } else if (password.length < USER_PASSWORD_MIN_LENGTH) {
      errors.password = translate('userManagement.passwordTooShort');
    } else if (password.length > USER_PASSWORD_MAX_LENGTH) {
      errors.password = translate('userManagement.passwordTooLong');
    }
  }

  if (options.mode === 'edit' && !isUserStatusValue(form.status)) {
    errors.status = translate('userManagement.statusRequired');
  }

  return errors;
}
