import assert from "node:assert/strict";
import { test } from "node:test";
import { FavoritesError } from "./api";
import { FavoritesStore } from "./favorites-store";

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (error: unknown) => void;
  const promise = new Promise<T>((done, fail) => { resolve = done; reject = fail; });
  return { promise, resolve, reject };
}

test("stored favorites become ready while GitHub synchronization is still pending", async () => {
  const sync = deferred<string[]>();
  const started = deferred<void>();
  const store = new FavoritesStore("alice", {
    read: async () => ["a/one"], sync: async () => { started.resolve(); return sync.promise; },
  });
  assert.equal(store.getSnapshot().ready, false);
  const loading = store.initialize();
  await started.promise;
  assert.equal(store.getSnapshot().ready, true);
  assert.equal(store.getSnapshot().loading, true);
  assert.deepEqual(store.getSnapshot().ids, ["a/one"]);
  sync.reject(new Error("GitHub unavailable"));
  await loading;
  assert.equal(store.getSnapshot().ready, true);
  store.cancel();
  assert.equal(store.getSnapshot().ready, false);
});

test("a failed write rolls back only its project and preserves another successful write", async () => {
  const first = deferred<void>();
  const store = new FavoritesStore("alice", { add: async (id) => { if (id === "a/one") await first.promise; } });
  const pending = store.toggle("a/one");
  assert.equal(await store.toggle("b/two"), true);
  first.reject(new Error("offline"));
  assert.equal(await pending, false);
  assert.deepEqual(store.getSnapshot().ids, ["b/two"]);
  assert.equal(store.getSnapshot().issue, "write_failed");
});

test("a failed removal restores its position without erasing a concurrent addition", async () => {
  const removal = deferred<void>();
  const store = new FavoritesStore("alice", {
    read: async () => ["a/one", "b/two"], sync: async () => ["a/one", "b/two"],
    remove: async () => removal.promise, add: async () => {},
  });
  await store.initialize();
  const pending = store.toggle("b/two");
  await store.toggle("c/three");
  removal.reject(new FavoritesError("permission_denied"));
  assert.equal(await pending, false);
  assert.deepEqual(new Set(store.getSnapshot().ids), new Set(["a/one", "b/two", "c/three"]));
  assert.equal(store.getSnapshot().issue, "permission_denied");
});

test("repeated clicks on an in-flight project do not send another write or report success", async () => {
  const write = deferred<void>();
  let calls = 0;
  const store = new FavoritesStore("alice", { add: async () => { calls++; await write.promise; } });
  const first = store.toggle("a/one");
  assert.equal(await store.toggle("a/one"), false);
  assert.equal(calls, 1);
  assert.equal(store.getSnapshot().saved.has("a/one"), true);
  write.resolve();
  assert.equal(await first, true);
});

test("a stale read cannot remove a write confirmed after the read started", async () => {
  const read = deferred<string[]>();
  const store = new FavoritesStore("alice", { read: async () => read.promise, sync: async () => [], add: async () => {} });
  const loading = store.refresh();
  await store.toggle("a/one");
  read.resolve([]);
  await loading;
  assert.deepEqual(store.getSnapshot().ids, ["a/one"]);
});

test("a stale sync cannot restore a project removed during synchronization", async () => {
  const sync = deferred<string[]>();
  const syncStarted = deferred<void>();
  const store = new FavoritesStore("alice", {
    read: async () => ["a/one"], sync: async () => { syncStarted.resolve(); return sync.promise; }, remove: async () => {},
  });
  const loading = store.refresh();
  await syncStarted.promise;
  await store.toggle("a/one");
  sync.resolve(["a/one"]);
  await loading;
  assert.deepEqual(store.getSnapshot().ids, []);
});

test("a read started during a pending write preserves that write when it completes", async () => {
  const write = deferred<void>();
  const read = deferred<string[]>();
  const store = new FavoritesStore("alice", { add: async () => write.promise, read: async () => read.promise, sync: async () => [] });
  const saving = store.toggle("a/one");
  const loading = store.refresh();
  write.resolve();
  await saving;
  read.resolve([]);
  await loading;
  assert.deepEqual(store.getSnapshot().ids, ["a/one"]);
});

test("a later refresh may accept external changes once previous local writes are settled", async () => {
  const store = new FavoritesStore("alice", { add: async () => {}, read: async () => [], sync: async () => [] });
  await store.toggle("a/one");
  await store.refresh();
  assert.deepEqual(store.getSnapshot().ids, []);
});

test("initialization and parallel refresh calls share a read; repeated initialization does not resync", async () => {
  const read = deferred<string[]>();
  let reads = 0, syncs = 0;
  const store = new FavoritesStore("alice", {
    read: async () => { reads++; return read.promise; }, sync: async () => { syncs++; return ["a/one"]; },
  });
  const first = store.initialize();
  assert.equal(store.refresh(), first);
  assert.equal(store.initialize(), first);
  read.resolve(["a/one"]);
  await first;
  await store.initialize();
  assert.equal(reads, 1);
  assert.equal(syncs, 1);
});

test("stored favorites stay visible when GitHub synchronization fails", async () => {
  const store = new FavoritesStore("alice", {
    read: async () => ["a/one"], sync: async () => { throw new FavoritesError("reauthorization_required"); },
  });
  await store.initialize();
  assert.deepEqual(store.getSnapshot().ids, ["a/one"]);
  assert.equal(store.getSnapshot().issue, "reauthorization_required");
  assert.equal(store.getSnapshot().loading, false);
});

test("logout cancels reads and writes and discards late responses", async () => {
  const read = deferred<string[]>();
  const write = deferred<void>();
  let readSignal!: AbortSignal, writeSignal!: AbortSignal;
  const store = new FavoritesStore("alice", {
    read: async (signal) => { readSignal = signal; return read.promise; },
    add: async (_id, signal) => { writeSignal = signal; return write.promise; },
  });
  const loading = store.refresh();
  await Promise.resolve();
  const saving = store.toggle("a/one");
  store.cancel();
  assert.equal(readSignal.aborted, true);
  assert.equal(writeSignal.aborted, true);
  read.resolve(["b/two"]);
  write.resolve();
  await loading;
  assert.equal(await saving, false);
  assert.deepEqual(store.getSnapshot().ids, []);
  assert.equal(store.getSnapshot().loading, false);
});

test("cancelled initialization can restart and old requests cannot clear the new loading state", async () => {
  const oldRead = deferred<string[]>();
  const newRead = deferred<string[]>();
  let reads = 0;
  const store = new FavoritesStore("alice", {
    read: async () => ++reads === 1 ? oldRead.promise : newRead.promise, sync: async () => ["new/project"],
  });
  const old = store.initialize();
  await Promise.resolve();
  store.cancel();
  const fresh = store.initialize();
  await Promise.resolve();
  oldRead.resolve(["old/project"]);
  await old;
  assert.equal(store.getSnapshot().loading, true);
  newRead.resolve(["new/project"]);
  await fresh;
  assert.deepEqual(store.getSnapshot().ids, ["new/project"]);
});

test("anonymous stores do not fetch or write", async () => {
  const store = new FavoritesStore(null, { read: async () => { assert.fail("unexpected read"); } });
  await store.initialize();
  assert.equal(await store.toggle("a/one"), false);
});
