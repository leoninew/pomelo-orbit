import { describe, expect, it } from 'vitest';
import { LogBuffer, LogReplayWindow } from './log-buffer';

describe('LogBuffer', () => {
  it('trims old lines while preserving the bounded suffix and tracking cumulative removedLines', () => {
    const buffer = new LogBuffer(100, 3);
    buffer.append('one\ntwo\n');
    const firstTrim = buffer.append('three\nfour\n');
    expect(buffer.text).toBe('three\nfour\n');
    expect(firstTrim.removedLines).toBe(2);
    expect(buffer.lines).toBe(3);
    expect(buffer.removedLines).toBe(2);

    const secondTrim = buffer.append('five\n');
    expect(buffer.text).toBe('four\nfive\n');
    expect(secondTrim.removedLines).toBe(1);
    expect(buffer.removedLines).toBe(3);

    buffer.clear();
    expect(buffer.removedLines).toBe(0);
    expect(buffer.lines).toBe(1);
  });

  it('bounds UTF-8 bytes even for one very long line', () => {
    const buffer = new LogBuffer(10, 100);
    buffer.append('中文中文中文');
    expect(buffer.text).toBe('文中文');
    expect(buffer.bytes).toBe(9);
    expect(buffer.text).not.toContain('\uFFFD');
  });

  it('safely handles single-line overflow when bytes are below maxBytes', () => {
    const buffer = new LogBuffer(100, 0);
    buffer.append('hello');
    expect(buffer.text).toBe('hello');
    expect(buffer.bytes).toBe(5);
  });
});

describe('LogReplayWindow', () => {
  it('skips overlap occurrences and preserves additional identical records', () => {
    const replay = new LogReplayWindow();
    expect(replay.accept('source', '2026-09-30T00:00:00Z same\n')).toBe(true);
    expect(replay.accept('source', '2026-09-30T00:00:00Z same\n')).toBe(true);
    replay.reconnect();
    expect(replay.accept('source', '2026-09-30T00:00:00Z same\n')).toBe(false);
    expect(replay.accept('source', '2026-09-30T00:00:00Z same\n')).toBe(false);
    expect(replay.accept('source', '2026-09-30T00:00:00Z same\n')).toBe(true);
    expect(replay.accept('rebuilt', '2026-09-30T00:00:00Z same\n')).toBe(true);
  });
});
