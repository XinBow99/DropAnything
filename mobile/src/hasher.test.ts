import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { HashRequest, HashResponse } from './hash-protocol';
import { createHasher } from './hasher';

/**
 * Stand-in for a Web Worker. Tests answer its requests by hand, which lets
 * them control exactly when each hash finishes.
 */
class FakeWorker {
  static all: FakeWorker[] = [];
  readonly inbox: HashRequest[] = [];
  private listeners: Array<(e: MessageEvent<HashResponse>) => void> = [];

  constructor() {
    FakeWorker.all.push(this);
  }

  addEventListener(_type: 'message', fn: (e: MessageEvent<HashResponse>) => void): void {
    this.listeners.push(fn);
  }

  postMessage(req: HashRequest): void {
    this.inbox.push(req);
  }

  reply(msg: HashResponse): void {
    for (const fn of this.listeners) fn({ data: msg } as MessageEvent<HashResponse>);
  }

  /** The request this worker is busy with, if any. */
  get current(): HashRequest | undefined {
    return this.inbox[this.inbox.length - 1];
  }
}

const tick = () => new Promise<void>((r) => setTimeout(r, 0));
const file = (name: string) => new File(['x'], name);

describe('createHasher', () => {
  beforeEach(() => {
    FakeWorker.all = [];
    vi.stubGlobal('Worker', FakeWorker);
  });
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('keeps at most poolSize files in flight, one per worker', async () => {
    const hasher = createHasher(2);
    expect(FakeWorker.all).toHaveLength(2);

    const names = ['a', 'b', 'c', 'd', 'e'];
    const results = names.map((n) => hasher.hash(file(n), () => {}));
    await tick();

    const busy = () => FakeWorker.all.map((w) => w.inbox.length);
    expect(busy()).toEqual([1, 1]); // c, d, e are waiting

    // Finish whatever each worker holds, one at a time, and check that the
    // next file goes to the worker that just became free.
    const seen: string[] = [];
    for (let round = 0; round < names.length; round++) {
      const worker = FakeWorker.all.find((w) => w.current && !seen.includes(w.current.file.name))!;
      const req = worker.current!;
      seen.push(req.file.name);
      worker.reply({ id: req.id, type: 'done', hash: `hash-of-${req.file.name}` });
      await tick();
      const inFlight = FakeWorker.all.filter((w) => w.current && !seen.includes(w.current.file.name));
      expect(inFlight.length).toBeLessThanOrEqual(2);
    }

    await expect(Promise.all(results)).resolves.toEqual(names.map((n) => `hash-of-${n}`));
    expect(seen.sort()).toEqual(names);
  });

  it('routes progress to the right caller', async () => {
    const hasher = createHasher(2);
    const progressA = vi.fn();
    const progressB = vi.fn();
    const pa = hasher.hash(file('a'), progressA);
    const pb = hasher.hash(file('b'), progressB);
    await tick();

    const [w1, w2] = FakeWorker.all;
    const reqA = [w1, w2].find((w) => w.current?.file.name === 'a')!;
    const reqB = [w1, w2].find((w) => w.current?.file.name === 'b')!;
    reqA.reply({ id: reqA.current!.id, type: 'progress', done: 5, total: 10 });
    reqB.reply({ id: reqB.current!.id, type: 'progress', done: 1, total: 4 });

    expect(progressA).toHaveBeenCalledWith(5, 10);
    expect(progressB).toHaveBeenCalledWith(1, 4);
    expect(progressA).toHaveBeenCalledTimes(1);

    reqA.reply({ id: reqA.current!.id, type: 'done', hash: 'ha' });
    reqB.reply({ id: reqB.current!.id, type: 'done', hash: 'hb' });
    await expect(Promise.all([pa, pb])).resolves.toEqual(['ha', 'hb']);
  });

  it('rejects a failed file and reuses its worker for the next one', async () => {
    const hasher = createHasher(1);
    const [worker] = FakeWorker.all;
    const bad = hasher.hash(file('bad'), () => {});
    const good = hasher.hash(file('good'), () => {});
    await tick();

    worker.reply({ id: worker.current!.id, type: 'error', message: 'read failed' });
    await expect(bad).rejects.toThrow('read failed');
    await tick();

    expect(worker.current!.file.name).toBe('good');
    worker.reply({ id: worker.current!.id, type: 'done', hash: 'hg' });
    await expect(good).resolves.toBe('hg');
  });
});
