import { describe, expect, it } from 'vitest';
import { EventStreamError, EventStreamParser } from './event-stream';

describe('EventStreamParser', () => {
  it('parses split CRLF, comments, multiline data and consecutive events', () => {
    const events: string[] = [];
    const parser = new EventStreamParser((data) => events.push(data));
    for (const text of [
      ': heartbeat\r',
      '\n\r',
      '\ndata: first\r',
      '\ndata: second\r\n\r',
      '\ndata: third\n\n',
    ]) {
      parser.feed(text);
    }
    parser.finish();
    expect(events).toEqual(['first\nsecond', 'third']);
  });

  it('flushes a trailing lone CR terminator on finish cleanly', () => {
    const events: string[] = [];
    const parser = new EventStreamParser((data) => events.push(data));
    parser.feed('data: done\r\n\r');
    parser.finish();
    expect(events).toEqual(['done']);
  });

  it('does not commit an incomplete event and tags error code incomplete', () => {
    const events: string[] = [];
    const parser = new EventStreamParser((data) => events.push(data));
    parser.feed('data: {"cursor":"partial"}\n');
    let caught: unknown;
    try {
      parser.finish();
    } catch (error) {
      caught = error;
    }
    expect(caught).toBeInstanceOf(EventStreamError);
    expect((caught as EventStreamError).message).toBe('Incomplete SSE event');
    expect((caught as EventStreamError).code).toBe('incomplete');
    expect(events).toEqual([]);
  });

  it('enforces size limit on oversized non-data lines and empty data lines', () => {
    const oversizedCommentParser = new EventStreamParser(() => {});
    let commentErr: unknown;
    try {
      oversizedCommentParser.feed(`:${'x'.repeat(2 * 1024 * 1024 + 1)}\n`);
    } catch (error) {
      commentErr = error;
    }
    expect(commentErr).toBeInstanceOf(EventStreamError);
    expect((commentErr as EventStreamError).code).toBe('size_limit');

    const emptyDataParser = new EventStreamParser(() => {});
    const emptyBatch = 'data:\n'.repeat(100_000);
    let dataErr: unknown;
    try {
      for (let i = 0; i < 22; i += 1) {
        emptyDataParser.feed(emptyBatch);
      }
    } catch (error) {
      dataErr = error;
    }
    expect(dataErr).toBeInstanceOf(EventStreamError);
    expect((dataErr as EventStreamError).code).toBe('size_limit');
  });

  it('resets buffered event state before invoking onData', () => {
    let calls = 0;
    const parser = new EventStreamParser(() => {
      calls += 1;
      if (calls === 1) {
        throw new Error('consumer failed');
      }
    });
    expect(() => parser.feed('data: first\n\n')).toThrow('consumer failed');
    parser.finish();
  });
});
