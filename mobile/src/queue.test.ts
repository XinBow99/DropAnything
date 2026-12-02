import { afterEach, describe, expect, it, vi } from 'vitest';
import { createBatcher, createLimiter } from './queue';

/** A promise you can settle from the outside. */
function deferred<T = void>() {
  let resolve!: (v: T) => void;
  let reject!: (e: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

/** Let pending promise callbacks run. */
const flushMicrotasks = () => new Promise<void>((r) => setTimeout(r, 0));

describe('createLimiter', () => {
  it('never runs more than `concurrency` tasks at once', async () => {
    const run = createLimiter(3);
    let active = 0;
    let maxActive = 0;
    const gates = Array.from({ length: 20 }, () => deferred());

    const all = gates.map((gate) =>
      run(async () => {
        active++;
        maxActive = Math.max(maxActive, active);
        await gate.promise;
        active--;
      }),
    );

    await flushMicrotasks();
    expect(active).toBe(3);
    // Release in a scrambled order.
    for (const i of [5, 0, 19, 2, 7, 1, 3, 4, 6, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18]) {
      gates[i].resolve();
      await flushMicrotasks();
      expect(active).toBeLessThanOrEqual(3);
    }
    await Promise.all(all);
    expect(maxActive).toBe(3);
    expect(active).toBe(0);
  });

  it('starts waiting tasks in submission order', async () => {
    const run = createLimiter(1);
    const started: number[] = [];
    await Promise.all(
      [0, 1, 2, 3, 4].map((n) =>
        run(async () => {
          started.push(n);
          await flushMicrotasks();
        }),
      ),
    );
    expect(started).toEqual([0, 1, 2, 3, 4]);
  });

  it('frees the slot when a task throws, and passes the error on', async () => {
    const run = createLimiter(1);
    const failing = run(async () => {
      throw new Error('boom');
    });
    const next = run(async () => 'ok');
    await expect(failing).rejects.toThrow('boom');
    await expect(next).resolves.toBe('ok');
  });

  // While a finishing task hands its slot to a waiter, the waiter only resumes
  // a few microtasks later. A newcomer arriving inside that window must not
  // grab the slot too. We cannot know the exact depth of the window, so try
  // the newcomer at every microtask depth around it.
  it.each(Array.from({ length: 20 }, (_, depth) => depth))(
    'never exceeds the limit when a newcomer arrives %i microtasks after a release',
    async (depth) => {
      const run = createLimiter(1);
      let active = 0;
      let maxActive = 0;
      const track = async (gate: Promise<void>) => {
        active++;
        maxActive = Math.max(maxActive, active);
        await gate;
        active--;
      };
      const a = deferred();
      const b = deferred();
      const c = deferred();
      const order: string[] = [];

      const pa = run(() => track(a.promise));
      const pb = run(() => (order.push('b'), track(b.promise)));
      await flushMicrotasks();

      a.resolve();
      let pc!: Promise<void>;
      let chain = Promise.resolve();
      for (let i = 0; i < depth; i++) chain = chain.then(() => undefined);
      await chain.then(() => {
        pc = run(() => (order.push('c'), track(c.promise)));
      });
      await flushMicrotasks();
      expect(maxActive).toBe(1);
      expect(order).toEqual(['b']); // C waits behind B

      b.resolve();
      await flushMicrotasks();
      c.resolve();
      await Promise.all([pa, pb, pc]);
      expect(order).toEqual(['b', 'c']);
      expect(maxActive).toBe(1);
    },
  );

  it('copes with 1000 queued tasks', async () => {
    const run = createLimiter(2);
    let active = 0;
    let maxActive = 0;
    let done = 0;
    await Promise.all(
      Array.from({ length: 1000 }, () =>
        run(async () => {
          active++;
          maxActive = Math.max(maxActive, active);
          await Promise.resolve();
          active--;
          done++;
        }),
      ),
    );
    expect(done).toBe(1000);
    expect(maxActive).toBe(2);
  });
});

describe('createBatcher', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it('flushes immediately when the batch is full', async () => {
    const flush = vi.fn(async (items: number[]) => items.map((n) => n * 10));
    const add = createBatcher(flush, { maxSize: 3, delayMs: 10_000 });

    const results = await Promise.all([add(1), add(2), add(3)]);
    expect(results).toEqual([10, 20, 30]);
    expect(flush).toHaveBeenCalledTimes(1);
    expect(flush).toHaveBeenCalledWith([1, 2, 3]);
  });

  it('flushes a partial batch after the delay, timed from its first item', async () => {
    vi.useFakeTimers();
    const flush = vi.fn(async (items: string[]) => items.map((s) => s.toUpperCase()));
    const add = createBatcher(flush, { maxSize: 50, delayMs: 300 });

    const pa = add('a');
    await vi.advanceTimersByTimeAsync(200);
    const pb = add('b'); // must not restart the timer
    expect(flush).not.toHaveBeenCalled();

    await vi.advanceTimersByTimeAsync(100);
    expect(flush).toHaveBeenCalledTimes(1);
    expect(flush).toHaveBeenCalledWith(['a', 'b']);
    await expect(Promise.all([pa, pb])).resolves.toEqual(['A', 'B']);
  });

  it('splits more items than maxSize into several batches, results in order', async () => {
    const flush = vi.fn(async (items: number[]) => items.map((n) => -n));
    const add = createBatcher(flush, { maxSize: 4, delayMs: 0 });
    const inputs = Array.from({ length: 10 }, (_, i) => i);

    const results = await Promise.all(inputs.map(add));
    expect(results).toEqual(inputs.map((n) => -n));
    expect(flush.mock.calls.map(([batch]) => batch)).toEqual([
      [0, 1, 2, 3],
      [4, 5, 6, 7],
      [8, 9],
    ]);
  });

  it('rejects only the items of a failed batch', async () => {
    let calls = 0;
    const add = createBatcher(
      async (items: number[]) => {
        calls++;
        if (calls === 1) throw new Error('network down');
        return items;
      },
      { maxSize: 2, delayMs: 0 },
    );

    const first = [add(1), add(2)];
    const second = [add(3), add(4)];
    await expect(first[0]).rejects.toThrow('network down');
    await expect(first[1]).rejects.toThrow('network down');
    await expect(Promise.all(second)).resolves.toEqual([3, 4]);
  });

  it('puts items added during an in-flight flush into the next batch', async () => {
    const gate = deferred();
    const batches: number[][] = [];
    const add = createBatcher(
      async (items: number[]) => {
        batches.push(items);
        if (batches.length === 1) await gate.promise;
        return items;
      },
      { maxSize: 2, delayMs: 0 },
    );

    const p1 = [add(1), add(2)];
    await flushMicrotasks();
    const p2 = [add(3), add(4)];
    gate.resolve();
    await Promise.all([...p1, ...p2]);
    expect(batches).toEqual([
      [1, 2],
      [3, 4],
    ]);
  });
});
