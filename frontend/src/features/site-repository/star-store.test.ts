import assert from "node:assert/strict";
import { test } from "node:test";
import { RepositoryStarError } from "./star-api";
import { RepositoryStarStore, STAR_STATUS_TTL } from "./star-store";

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => { resolve = done; });
  return { promise, resolve };
}

test("cached false survives consumers changing and expires at five minutes", async () => {
  let now = 1000;
  let reads = 0;
  const store = new RepositoryStarStore("alice", { now: () => now, read: async () => { reads++; return reads > 1; } });
  assert.equal(await store.check(), false);
  let updates = 0;
  const unsubscribe = store.subscribe(() => { updates++; });
  const cached = store.getSnapshot();
  now += STAR_STATUS_TTL - 1;
  assert.equal(await store.check(), false);
  assert.equal(store.getSnapshot(), cached);
  assert.equal(updates, 0, "cache hit must not enter checking or flash a loading state");
  assert.equal(reads, 1);
  unsubscribe();
  now++;
  assert.equal(await store.check(), true);
  assert.equal(reads, 2);
});

test("navigation shares an in-flight read and does not cancel it", async () => {
  const upstream = deferred<boolean>();
  let signal!: AbortSignal;
  let reads = 0;
  const store = new RepositoryStarStore("alice", { read: async (value) => { signal = value; reads++; return upstream.promise; } });
  const unsubscribe = store.subscribe(() => {});
  const first = store.check();
  await Promise.resolve();
  unsubscribe(); // The old navigation component unmounts.
  const second = store.check(); // A new page uses the same provider.
  assert.equal(signal.aborted, false);
  assert.equal(first, second);
  upstream.resolve(true);
  assert.deepEqual(await Promise.all([first, second]), [true, true]);
  assert.equal(reads, 1);
});

test("a confirmed write updates shared status and coalesces repeated clicks", async () => {
  const upstream = deferred<void>();
  let reads = 0, writes = 0, refreshes = 0;
  const started = deferred<void>();
  const store = new RepositoryStarStore("alice", {
    read: async () => { reads++; return false; },
    write: async () => { writes++; started.resolve(); return upstream.promise; },
    onStarred: () => { refreshes++; },
  });
  await store.check();
  const first = store.star();
  const second = store.star();
  assert.equal(first, second);
  await started.promise;
  const checkingDuringWrite = store.check();
  assert.equal(store.getSnapshot().state, "saving");
  upstream.resolve();
  await first;
  assert.equal(await checkingDuringWrite, true);
  assert.equal(await store.check(), true);
  await store.star();
  assert.equal(reads, 1);
  assert.equal(writes, 1);
  assert.equal(refreshes, 1);
  assert.equal(store.getSnapshot().state, "ready");
});

test("expired status is rechecked before writing and failures are not cached as false", async () => {
  let now = 1000, reads = 0, writes = 0;
  let error = false;
  const store = new RepositoryStarStore("alice", {
    now: () => now,
    read: async () => { reads++; if (error) throw new Error("offline"); return reads > 2; },
    write: async () => { writes++; },
  });
  assert.equal(await store.check(), false);
  now += STAR_STATUS_TTL;
  error = true;
  await assert.rejects(store.check(), /offline/);
  assert.equal(store.getSnapshot().starred, null);
  assert.equal(store.getSnapshot().checkedAt, null);
  error = false;
  await store.star();
  assert.equal(store.getSnapshot().starred, true);
  assert.equal(writes, 0, "GitHub already has the Star after the fresh check");
});

test("account change cancels reads and late results cannot populate the new account", async () => {
  const upstream = deferred<boolean>();
  let signal!: AbortSignal;
  const alice = new RepositoryStarStore("alice", { read: async (value) => { signal = value; return upstream.promise; } });
  const pending = alice.check();
  const rejected = assert.rejects(pending, { name: "AbortError" });
  await Promise.resolve();
  alice.cancel();
  assert.equal(signal.aborted, true);
  const bob = new RepositoryStarStore("bob", { read: async () => false });
  assert.equal(await bob.check(), false);
  upstream.resolve(true); // Simulate an upstream that completes despite cancellation.
  await rejected;
  assert.equal(alice.getSnapshot().starred, null);
  assert.equal(bob.getSnapshot().starred, false);
  const anonymous = new RepositoryStarStore(null, { read: async () => { throw new Error("must not request"); } });
  await assert.rejects(anonymous.check(), (error) => error instanceof RepositoryStarError && error.status === 401);
});

test("logout cancels a pending write and late success cannot restore old user state", async () => {
  const upstream = deferred<void>();
  const started = deferred<void>();
  let signal!: AbortSignal;
  let refreshes = 0;
  const store = new RepositoryStarStore("alice", {
    read: async () => false,
    write: async (value) => { signal = value; started.resolve(); return upstream.promise; },
    onStarred: () => { refreshes++; },
  });
  const pending = store.star();
  const rejected = assert.rejects(pending, { name: "AbortError" });
  await started.promise;
  store.cancel();
  assert.equal(signal.aborted, true);
  upstream.resolve();
  await rejected;
  assert.equal(store.getSnapshot().starred, null);
  assert.equal(refreshes, 0);
});

test("rate-limit cooldown is shared across consumers and permits retry only after expiry", async () => {
  let now = 1000, reads = 0;
  const store = new RepositoryStarStore("alice", {
    now: () => now,
    read: async () => { reads++; if (reads === 1) throw new RepositoryStarError(429, "github_rate_limited", 60); return false; },
  });
  await assert.rejects(store.check());
  const retryAt = store.getSnapshot().retryAt;
  await assert.rejects(store.star());
  await assert.rejects(store.check());
  assert.equal(reads, 1);
  assert.equal(store.getSnapshot().retryAt, retryAt);
  now += 60_000;
  store.clearExpiredLimit();
  assert.equal(await store.check(), false);
  assert.equal(reads, 2);
});
