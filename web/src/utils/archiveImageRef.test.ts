import { describe, expect, it } from 'vitest';
import { archiveImageRef } from './archiveImageRef';

describe('archiveImageRef', () => {
  it('formats lowercase registry host with namespace and tag', () => {
    expect(archiveImageRef('Registry.Example:5000', 'team', 'orders', '<runtime_datetime>')).toBe(
      'registry.example:5000/team/orders:<runtime_datetime>'
    );
  });

  it('omits empty or undefined namespace', () => {
    expect(archiveImageRef('Registry.Example', '', 'worker', '20261215-120530')).toBe(
      'registry.example/worker:20261215-120530'
    );
    expect(archiveImageRef('Registry.Example', undefined, 'worker', 'v1')).toBe(
      'registry.example/worker:v1'
    );
  });

  it.each(['docker.io', 'Index.Docker.IO'])(
    'normalizes Docker Hub host and adds library/ for bare image (%s)',
    (host) => {
      expect(archiveImageRef(host, '', 'orders', '20261215-120530')).toBe(
        'docker.io/library/orders:20261215-120530'
      );
    }
  );

  it.each([
    ['team', 'orders'],
    ['', 'team/orders'],
  ])('preserves qualified Docker Hub path (namespace %j, image %j)', (namespace, imageName) => {
    expect(archiveImageRef('index.docker.io', namespace, imageName, '<runtime_datetime>')).toBe(
      'docker.io/team/orders:<runtime_datetime>'
    );
  });
});
