import { describe, expect, it } from 'vitest';
import { archiveImageNameError, archiveImageRef, stageArchiveBindings } from './archiveBindings';

const base = { collector: 'docker_image', reference: 'local', command: '', format: '' };
const artifacts = [
  { ...base, name: 'api', component_name: 'web', registry_id: 'shared', image_name: 'orders' },
  { ...base, name: 'ui', registry_id: 'ci', image_name: 'frontend' },
  { ...base, name: 'worker' },
  { ...base, name: 'report', collector: 'file' },
];

describe('stage archive bindings', () => {
  it('adds a target to an unbound image output', () => {
    expect(
      stageArchiveBindings([artifacts[2], artifacts[3]], 'worker', {
        registry_id: 'ci',
        image_name: 'jobs',
      })
    ).toEqual({ items: [{ artifact_name: 'worker', registry_id: 'ci', image_name: 'jobs' }] });
  });

  it('replaces one output while preserving the other image bindings', () => {
    expect(
      stageArchiveBindings(artifacts, 'api', { registry_id: 'ci', image_name: 'orders-api' })
    ).toEqual({
      items: [
        { artifact_name: 'api', registry_id: 'ci', image_name: 'orders-api' },
        { artifact_name: 'ui', registry_id: 'ci', image_name: 'frontend' },
      ],
    });
  });

  it('clears just the selected image output', () => {
    expect(stageArchiveBindings(artifacts, 'api')).toEqual({
      items: [{ artifact_name: 'ui', registry_id: 'ci', image_name: 'frontend' }],
    });
  });

  it('sends an explicit empty list when clearing the last target', () => {
    expect(stageArchiveBindings([artifacts[0], artifacts[2]], 'api')).toEqual({ items: [] });
  });
});

describe('archive image name', () => {
  it('accepts a lowercase repository path', () => {
    expect(archiveImageNameError('services/orders-api')).toBe('');
  });

  it('requires a name without a tag', () => {
    expect(archiveImageNameError('')).toBe('pipeline.archive.imageNameRequired');
    expect(archiveImageNameError('orders:latest')).toBe('pipeline.archive.imageNameInvalid');
  });
});

describe('archive image reference', () => {
  it('previews the destination with a lowercase host and a namespace', () => {
    expect(archiveImageRef('Registry.Example:5000', 'team', 'orders', '<runtime_datetime>')).toBe(
      'registry.example:5000/team/orders:<runtime_datetime>'
    );
  });

  it('uses the frozen tag and skips an empty namespace', () => {
    expect(archiveImageRef('Registry.Example', '', 'worker', '20261215-120530')).toBe(
      'registry.example/worker:20261215-120530'
    );
  });

  it.each(['docker.io', 'Index.Docker.IO'])('uses the Docker Hub library path for %s', (host) => {
    expect(archiveImageRef(host, '', 'orders', '20261215-120530')).toBe(
      'docker.io/library/orders:20261215-120530'
    );
  });

  it.each([
    ['team', 'orders'],
    ['', 'team/orders'],
  ])('keeps a qualified Docker Hub path (namespace %j, image %j)', (namespace, imageName) => {
    expect(archiveImageRef('index.docker.io', namespace, imageName, '<runtime_datetime>')).toBe(
      'docker.io/team/orders:<runtime_datetime>'
    );
  });
});
