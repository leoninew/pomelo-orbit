import { describe, expect, it } from 'vitest';
import { statusColor } from './status';

describe('statusColor', () => {
  it('maps pipeline task statuses to Scheme A signal colors', () => {
    expect(statusColor('waiting_to_run')).toBe('#f59e0b');
    expect(statusColor('running')).toBe('#0094f0');
    expect(statusColor('ran_to_completion')).toBe('#00b57d');
    expect(statusColor('faulted')).toBe('#ef4444');
    expect(statusColor('canceled')).toBe('#707a8c');
  });

  it('falls back to neutral slate for empty or unknown statuses', () => {
    expect(statusColor(undefined)).toBe('#707a8c');
    expect(statusColor('')).toBe('#707a8c');
    expect(statusColor('unknown_status')).toBe('#707a8c');
  });
});
