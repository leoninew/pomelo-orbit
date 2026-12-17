export const ROLE_CODE_MAX_LENGTH = 50;
export const ROLE_NAME_MAX_LENGTH = 100;
export const ROLE_DESCRIPTION_MAX_LENGTH = 500;
export const ROLE_CODE_PATTERN = /^[A-Za-z0-9_-]+$/;

export interface RoleFormState {
  code: string;
  name: string;
  description: string;
}

export interface RoleFormErrors {
  code: string;
  name: string;
  description: string;
}

export interface RoleFormValue {
  code: string;
  name: string;
  description?: string;
}

export type RoleTranslateFn = (key: string) => string;

export function runeLength(value: string): number {
  return Array.from(value).length;
}

export function isAbortError(error: unknown): boolean {
  if (!error || typeof error !== 'object') {
    return false;
  }
  const maybeError = error as { code?: unknown; name?: unknown };
  return maybeError.code === 'ERR_CANCELED' || maybeError.name === 'AbortError';
}

export function validateRoleForm(
  form: RoleFormState,
  t: RoleTranslateFn = (key) => key
): {
  valid: boolean;
  errors: RoleFormErrors;
  value: RoleFormValue;
} {
  const code = form.code.trim();
  const name = form.name.trim();
  const description = form.description.trim();

  const codeError = !code
    ? t('roleManagement.codeRequired')
    : !ROLE_CODE_PATTERN.test(code)
      ? t('roleManagement.codeInvalid')
      : runeLength(code) > ROLE_CODE_MAX_LENGTH
        ? t('roleManagement.codeTooLong')
        : '';

  const nameError = !name
    ? t('roleManagement.nameRequired')
    : runeLength(name) > ROLE_NAME_MAX_LENGTH
      ? t('roleManagement.nameTooLong')
      : '';

  const descriptionError =
    runeLength(description) > ROLE_DESCRIPTION_MAX_LENGTH
      ? t('roleManagement.descriptionTooLong')
      : '';

  const errors: RoleFormErrors = {
    code: codeError,
    name: nameError,
    description: descriptionError,
  };

  return {
    valid: !errors.code && !errors.name && !errors.description,
    errors,
    value: {
      code,
      name,
      description: description || undefined,
    },
  };
}
