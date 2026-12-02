import { describe, expect, it } from 'vitest';
import { archiveRows, archiveUpdate } from './archiveBindings';

const base = { collector: 'docker_image', reference: 'local', command: '', format: '' };
const artifacts = [
  { ...base, name: 'api', component_name: 'web', registry_id: 'shared', image_name: 'orders' },
  { ...base, name: 'worker' },
  { ...base, name: 'report', collector: 'file' },
];

describe('stage archive bindings', () => {
  it('changes one image output without component or non-image fields', () => {
    const rows = archiveRows(artifacts);
    Object.assign(rows[1], { registry_id: 'ci', image_name: 'jobs' });
    expect(archiveUpdate(rows, artifacts)).toEqual({
      errors: ['', ''],
      bindings: {
        items: [
          { artifact_name: 'api', registry_id: 'shared', image_name: 'orders' },
          { artifact_name: 'worker', registry_id: 'ci', image_name: 'jobs' },
        ],
      },
    });
  });

  it('distinguishes unchanged bindings from clearing the last target', () => {
    const rows = archiveRows(artifacts);
    expect(archiveUpdate(rows, artifacts).bindings).toBeUndefined();
    rows[0].registry_id = '';
    expect(archiveUpdate(rows, artifacts).bindings).toEqual({ items: [] });
  });
});
