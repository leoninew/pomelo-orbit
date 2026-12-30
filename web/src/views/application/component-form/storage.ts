import type {
  ComponentMount,
  VersionComponentMountsUpdateReq,
} from '@/gen/proto/orbit/v1/application/version';
import { controlledFileModePattern, mountSourceTypeValues } from './constants';
import { optionalText } from './primitives';
import type { ComponentForm, ComponentFormValidation, MountFieldErrors, MountRow } from './types';

export function emptyMountRow(): MountRow {
  return {
    source_type: '',
    source: '',
    target: '',
    read_only: false,
    source_is_host_path: false,
    shared: false,
    content: '',
    mode: '',
    ignore_if_exists: false,
  };
}

export function isAbsoluteMountSource(source: string): boolean {
  return source.startsWith('/') || /^[A-Za-z]:\//.test(source);
}

export function isExplicitMountSource(source: string): boolean {
  if (isAbsoluteMountSource(source)) {
    return true;
  }
  return source.startsWith('./') && !source.includes('\\') && !source.split('/').includes('..');
}

export function isValidControlledFileMode(mode: string): boolean {
  return controlledFileModePattern.test(mode);
}

export function validateMountRow(row: MountRow): MountFieldErrors {
  const invalidMountKey = 'application.componentDetail.validation.rowIncomplete';
  let sourceTypeError = mountSourceTypeValues.includes(row.source_type) ? '' : invalidMountKey;
  const source = row.source.trim();
  let sourceError = source ? '' : invalidMountKey;
  if (
    source &&
    ['directory', 'file', 'controlled_file'].includes(row.source_type) &&
    (!isExplicitMountSource(source) || (row.source_is_host_path && !isAbsoluteMountSource(source)))
  ) {
    sourceError = invalidMountKey;
  }
  if (row.shared && (row.source_type !== 'directory' || !isAbsoluteMountSource(source))) {
    sourceError = 'application.componentDetail.validation.sharedSource';
  }
  const contentOptionsAllowed = row.source_type === 'controlled_file';
  if (!sourceTypeError) {
    if (contentOptionsAllowed && row.read_only) {
      sourceTypeError = invalidMountKey;
    } else if (
      !contentOptionsAllowed &&
      (row.content !== '' || row.mode !== '' || row.ignore_if_exists)
    ) {
      sourceTypeError = invalidMountKey;
    } else if (
      row.source_is_host_path &&
      row.source_type !== 'directory' &&
      row.source_type !== 'file'
    ) {
      sourceTypeError = invalidMountKey;
    } else if (contentOptionsAllowed && !isValidControlledFileMode(row.mode)) {
      sourceTypeError = invalidMountKey;
    }
  }
  return {
    source_type: sourceTypeError,
    source: sourceError,
    target: row.target.trim() ? '' : invalidMountKey,
  };
}

function buildMounts(rows: MountRow[]): ComponentMount[] | null {
  const mounts: ComponentMount[] = [];
  for (const row of rows) {
    const errors = validateMountRow(row);
    if (errors.source_type || errors.source || errors.target) {
      return null;
    }
    mounts.push({
      source_type: row.source_type,
      source: row.source.trim(),
      target: row.target.trim(),
      read_only: row.read_only,
      source_is_host_path: row.source_is_host_path,
      shared: row.shared,
      content: optionalText(row.content),
      mode: row.mode,
      ignore_if_exists: row.ignore_if_exists,
    });
  }
  return mounts;
}

export function componentMountsRequestFromForm(
  form: Pick<ComponentForm, 'mounts'>
): ComponentFormValidation<VersionComponentMountsUpdateReq> {
  const mounts = buildMounts(form.mounts);
  if (mounts === null) {
    return { valid: false, error: 'mounts' };
  }
  return { valid: true, value: { mounts } };
}
