export function inputText(value: string | undefined): string {
  return value === undefined ? '' : value;
}

export function isInteger(value: string): boolean {
  return /^-?\d+$/.test(value) && Number.isSafeInteger(Number(value));
}

export function isValidPortNumber(value: string): boolean {
  if (!isInteger(value)) {
    return false;
  }
  const port = Number(value);
  return port >= 1 && port <= 65535;
}

export function optionalText(value: string): string | undefined {
  return value === '' ? undefined : value;
}

export function optionalNonNegativeInteger(value: string): number | undefined | null {
  if (value === '') {
    return undefined;
  }
  if (!isInteger(value) || Number(value) < 0) {
    return null;
  }
  return Number(value);
}
