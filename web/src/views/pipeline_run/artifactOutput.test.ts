import { describe, expect, it } from 'vitest';
import { artifactOutput } from './artifactOutput';

describe('artifact output', () => {
  const artifact = {
    image_ref: 'registry.example/team/orders:run-01EXAMPLE',
    location: 'reports/build.json',
    value: 'build succeeded',
  };

  it.each([
    ['docker_image', artifact.image_ref],
    ['file', artifact.location],
    ['command', artifact.value],
  ])('uses the output of the %s collector', (collector, output) => {
    expect(artifactOutput({ ...artifact, collector })).toBe(output);
  });
});
