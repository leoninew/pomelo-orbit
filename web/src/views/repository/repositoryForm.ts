export type RepositoryFormFields = 'name' | 'code' | 'repository_url';

export type RepositoryFormErrors = Partial<Record<RepositoryFormFields, string>>;

export type RepositoryFormInput = {
  name: string;
  code?: string;
  repository_type: string;
  repository_url: string;
};

export type RepositoryFormFeedback =
  { kind: 'field'; errors: RepositoryFormErrors } | { kind: 'form'; message: string };

export const DEFAULT_REPOSITORY_BRANCH = 'master';

export const PIPELINE_BUILTIN_VARIABLES = [
  'repository_code',
  'repository_url',
  'repository_ref',
  'runtime_datetime',
] as const;

const builtinVariableSet = new Set<string>(PIPELINE_BUILTIN_VARIABLES);

export function isPipelineBuiltinVariable(name: string): boolean {
  return builtinVariableSet.has(name.trim());
}

export function normalizeDefaultBranch(branch: string): string {
  return branch.trim() || DEFAULT_REPOSITORY_BRANCH;
}

export function validateRepositoryForm(
  form: RepositoryFormInput,
  options: { requireCode: boolean; t?: (key: string) => string }
): RepositoryFormErrors {
  const translate = options.t ?? ((key: string) => key);
  const errors: RepositoryFormErrors = {};

  if (!form.name.trim()) {
    errors.name = translate('repository.validation.nameRequired');
  }
  if (options.requireCode && (!form.code?.trim() || !/^[a-z0-9_-]+$/.test(form.code.trim()))) {
    errors.code = translate('repository.validation.codeInvalid');
  }
  if (!form.repository_url.trim()) {
    errors.repository_url =
      form.repository_type === 'local_directory'
        ? translate('repository.validation.localDirectoryRequired')
        : translate('repository.validation.repositoryUrlRequired');
  }

  return errors;
}

export function validateRepositoryVariableName(
  name: string,
  existingNames: Iterable<string>,
  t: (key: string) => string = (key) => key
): string {
  const trimmed = name.trim();
  if (!trimmed) {
    return t('repository.variables.nameRequired');
  }
  if (isPipelineBuiltinVariable(trimmed)) {
    return t('repository.variables.nameBuiltin');
  }
  for (const existing of existingNames) {
    if (existing === trimmed) {
      return t('repository.variables.nameDuplicate');
    }
  }
  return '';
}

export function repositoryFormFeedback(
  error: unknown,
  t: (key: string) => string = (key) => key
): RepositoryFormFeedback | undefined {
  const apiError = error as { code?: unknown; kind?: unknown; message?: unknown } | undefined;
  if (
    !apiError ||
    apiError.kind !== 'api' ||
    (apiError.code !== 'validation_failed' && apiError.code !== 'conflict') ||
    typeof apiError.message !== 'string'
  ) {
    return undefined;
  }

  const message = apiError.message || t('repository.validation.invalidSubmission');
  if (
    /^Invalid local source path:|^local directory repositories?|^repository_url\b/i.test(message)
  ) {
    return { kind: 'field', errors: { repository_url: message } };
  }
  if (/^Repository code '\S+' already exists$/i.test(message)) {
    return { kind: 'field', errors: { code: message } };
  }
  if (/\brepository_url\b/i.test(message)) {
    return { kind: 'field', errors: { repository_url: message } };
  }

  return { kind: 'form', message };
}
