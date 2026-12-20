import { describe, expect, it } from 'vitest';
import { isProjectInitializationPath, projectPath, stripProjectPrefix } from './projectScope';

describe('projectScope', () => {
  describe('projectPath', () => {
    it('builds project root paths when subPath is omitted, empty, or "/"', () => {
      expect(projectPath('proj-1')).toBe('/p/proj-1');
      expect(projectPath('proj-1', '')).toBe('/p/proj-1');
      expect(projectPath('proj-1', '/')).toBe('/p/proj-1');
    });

    it('normalizes leading slashes and encodes project IDs', () => {
      expect(projectPath('proj-1', '/gateway')).toBe('/p/proj-1/gateway');
      expect(projectPath('proj-1', 'service/svc-1')).toBe('/p/proj-1/service/svc-1');
      expect(projectPath('proj/with space', '/repository')).toBe(
        '/p/proj%2Fwith%20space/repository'
      );
    });
  });

  describe('stripProjectPrefix', () => {
    it('extracts decoded projectId and normalized subPath', () => {
      expect(stripProjectPrefix('/p/proj-1')).toEqual({
        projectId: 'proj-1',
        subPath: '/',
      });
      expect(stripProjectPrefix('/p/proj-1/gateway')).toEqual({
        projectId: 'proj-1',
        subPath: '/gateway',
      });
      expect(stripProjectPrefix('/p/proj%2F1/service/svc-2')).toEqual({
        projectId: 'proj/1',
        subPath: '/service/svc-2',
      });
    });

    it('returns null for non-project paths or invalid URI encoding', () => {
      expect(stripProjectPrefix('/')).toBeNull();
      expect(stripProjectPrefix('/projects')).toBeNull();
      expect(stripProjectPrefix('/gateway')).toBeNull();
      expect(stripProjectPrefix('/p/')).toBeNull();
      expect(stripProjectPrefix('/p/%E0%A4%A/gateway')).toBeNull();
    });
  });

  describe('isProjectInitializationPath', () => {
    it('recognizes the wizard path only', () => {
      expect(isProjectInitializationPath('/project/abc/initialization')).toBe(true);
      expect(isProjectInitializationPath('/project/abc/initialization/')).toBe(true);
      expect(isProjectInitializationPath('/p/abc/gateway')).toBe(false);
    });
  });
});
