import { describe, expect, it } from 'vitest';
import { ApiError } from '@/utils/api-error';
import { isTerminalDeploymentRefreshError, parseDeploymentPullPolicy } from './deploymentDetail';

describe('deploymentDetail helpers', () => {
  it('parses pull_policy safely and detects terminal refresh errors', () => {
    expect(parseDeploymentPullPolicy('{"pull_policy":"always"}')).toBe('always');
    expect(parseDeploymentPullPolicy('invalid-json')).toBeUndefined();
    expect(parseDeploymentPullPolicy(undefined)).toBeUndefined();
    expect(isTerminalDeploymentRefreshError(new ApiError('Not Found', 404))).toBe(true);
    expect(isTerminalDeploymentRefreshError(new ApiError('Forbidden', 403))).toBe(true);
    expect(isTerminalDeploymentRefreshError(new ApiError('Network', undefined))).toBe(false);
    expect(isTerminalDeploymentRefreshError(new ApiError('Server Error', 502))).toBe(false);
  });
});
