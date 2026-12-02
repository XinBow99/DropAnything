// Concurrency helpers for the upload pipeline. Kept free of DOM and network
// code so they can be unit-tested on their own.

/**
 * Returns a function that runs async tasks with at most `concurrency` of them
 * in flight. Waiting tasks start in the order they were submitted.
 */
export function createLimiter(concurrency: number) {
  let active = 0;
  const waiting: Array<() => void> = [];

  return async function run<T>(task: () => Promise<T>): Promise<T> {
    if (active < concurrency) {
      active++;
    } else {
      // The slot is handed over directly by the finishing task (see finally),
      // so a newcomer can never sneak in between and exceed the limit.
      await new Promise<void>((resolve) => waiting.push(resolve));
    }
    try {
      return await task();
    } finally {
      const next = waiting.shift();
      if (next) next();
      else active--;
    }
  };
}

export interface BatcherOptions {
  /** Flush as soon as this many items are waiting. */
  maxSize: number;
  /** Otherwise flush this long after the first item of a batch arrived. */
  delayMs: number;
}

/**
 * Collects single items into batches for one bulk call. `add` resolves with
 * the result for that item; `flush` must return results in input order.
 */
export function createBatcher<I, R>(flush: (items: I[]) => Promise<R[]>, opts: BatcherOptions) {
  let batch: Array<{ item: I; resolve(r: R): void; reject(e: unknown): void }> = [];
  let timer: ReturnType<typeof setTimeout> | undefined;

  function fire(): void {
    clearTimeout(timer);
    timer = undefined;
    const current = batch;
    batch = [];
    flush(current.map((entry) => entry.item)).then(
      (results) => current.forEach((entry, i) => entry.resolve(results[i])),
      (err: unknown) => current.forEach((entry) => entry.reject(err)),
    );
  }

  return function add(item: I): Promise<R> {
    return new Promise<R>((resolve, reject) => {
      batch.push({ item, resolve, reject });
      if (batch.length >= opts.maxSize) fire();
      else timer ??= setTimeout(fire, opts.delayMs);
    });
  };
}
