const MAX_EVENT_SIZE = 2 * 1024 * 1024;

export type EventStreamErrorCode = 'incomplete' | 'size_limit';

export class EventStreamError extends Error {
  constructor(
    message: string,
    readonly code?: EventStreamErrorCode
  ) {
    super(message);
    this.name = 'EventStreamError';
  }
}

export class EventStreamParser {
  private buffer = '';
  private data: string[] = [];
  private eventSize = 0;

  constructor(private readonly onData: (data: string) => void) {}

  feed(text: string) {
    this.buffer += text;
    for (;;) {
      const end = this.buffer.search(/[\r\n]/);
      if (end < 0 || (this.buffer[end] === '\r' && end === this.buffer.length - 1)) {
        break;
      }
      if (end > MAX_EVENT_SIZE) {
        throw new EventStreamError('SSE line exceeds size limit', 'size_limit');
      }
      const line = this.buffer.slice(0, end);
      const length = this.buffer[end] === '\r' && this.buffer[end + 1] === '\n' ? 2 : 1;
      this.buffer = this.buffer.slice(end + length);
      if (!line) {
        const pending = this.data;
        this.data = [];
        this.eventSize = 0;
        if (pending.length) {
          this.onData(pending.join('\n'));
        }
      } else if (line.startsWith('data:')) {
        const value = line.slice(5).replace(/^ /, '');
        this.eventSize += value.length + 1;
        if (this.eventSize > MAX_EVENT_SIZE) {
          throw new EventStreamError('SSE event exceeds size limit', 'size_limit');
        }
        this.data.push(value);
      }
    }
    if (this.buffer.length > MAX_EVENT_SIZE) {
      throw new EventStreamError('SSE line exceeds size limit', 'size_limit');
    }
  }

  finish() {
    if (this.buffer.endsWith('\r')) {
      this.feed('\n');
    }
    if (this.buffer || this.data.length) {
      throw new EventStreamError('Incomplete SSE event', 'incomplete');
    }
  }
}
