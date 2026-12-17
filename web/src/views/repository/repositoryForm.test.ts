import { describe, expect, it } from 'vitest';
import {
  DEFAULT_REPOSITORY_BRANCH,
  normalizeDefaultBranch,
  repositoryFormFeedback,
  validateRepositoryForm,
  validateRepositoryVariableName,
} from './repositoryForm';

function apiError(message: string, code: 'validation_failed' | 'conflict' | 'network_error') {
  return { message, code, kind: code === 'network_error' ? 'network' : 'api' };
}

describe('validateRepositoryForm', () => {
  it('assigns a missing local directory to repository_url using i18n key or translator', () => {
    expect(
      validateRepositoryForm(
        {
          name: 'Repository',
          code: 'repository',
          repository_type: 'local_directory',
          repository_url: '  ',
        },
        { requireCode: true }
      )
    ).toEqual({ repository_url: 'repository.validation.localDirectoryRequired' });

    expect(
      validateRepositoryForm(
        {
          name: ' ',
          code: 'Bad Code',
          repository_type: 'remote_git',
          repository_url: '',
        },
        { requireCode: true, t: (key) => `tr:${key}` }
      )
    ).toEqual({
      name: 'tr:repository.validation.nameRequired',
      code: 'tr:repository.validation.codeInvalid',
      repository_url: 'tr:repository.validation.repositoryUrlRequired',
    });
  });

  it('accepts underscores in repository codes and normalizes blank default branch to master', () => {
    expect(
      validateRepositoryForm(
        {
          name: 'Repository',
          code: 'repository_code',
          repository_type: 'remote_git',
          repository_url: 'https://example.test/repository.git',
        },
        { requireCode: true }
      )
    ).toEqual({});
    expect(normalizeDefaultBranch('   ')).toBe(DEFAULT_REPOSITORY_BRANCH);
    expect(normalizeDefaultBranch('  develop  ')).toBe('develop');
  });
});

describe('validateRepositoryVariableName', () => {
  it('rejects empty, built-in pipeline variables, and duplicates', () => {
    expect(validateRepositoryVariableName('  ', [])).toBe('repository.variables.nameRequired');
    expect(validateRepositoryVariableName('repository_code', [])).toBe(
      'repository.variables.nameBuiltin'
    );
    expect(validateRepositoryVariableName('repository_url', [])).toBe(
      'repository.variables.nameBuiltin'
    );
    expect(validateRepositoryVariableName('repository_ref', [])).toBe(
      'repository.variables.nameBuiltin'
    );
    expect(validateRepositoryVariableName('runtime_datetime', [])).toBe(
      'repository.variables.nameBuiltin'
    );
    expect(validateRepositoryVariableName('DEPLOY_ENV', ['DEPLOY_ENV'])).toBe(
      'repository.variables.nameDuplicate'
    );
    expect(validateRepositoryVariableName('DEPLOY_ENV', ['OTHER'])).toBe('');
  });
});

describe('repositoryFormFeedback', () => {
  it('assigns local source validation to repository_url', () => {
    expect(
      repositoryFormFeedback(
        apiError('Invalid local source path: directory does not exist', 'validation_failed')
      )
    ).toEqual({
      kind: 'field',
      errors: { repository_url: 'Invalid local source path: directory does not exist' },
    });
  });

  it('assigns duplicate repository codes to code', () => {
    expect(
      repositoryFormFeedback(apiError("Repository code 'repository' already exists", 'conflict'))
    ).toEqual({
      kind: 'field',
      errors: { code: "Repository code 'repository' already exists" },
    });
  });

  it('keeps other validation failures inside the dialog and uses fallback key when message is empty', () => {
    expect(
      repositoryFormFeedback(apiError('Unsupported repository_type', 'validation_failed'))
    ).toEqual({ kind: 'form', message: 'Unsupported repository_type' });
    expect(repositoryFormFeedback(apiError('', 'validation_failed'))).toEqual({
      kind: 'form',
      message: 'repository.validation.invalidSubmission',
    });
  });

  it('does not turn network failures into form errors', () => {
    expect(repositoryFormFeedback(apiError('Network error', 'network_error'))).toBeUndefined();
  });
});
