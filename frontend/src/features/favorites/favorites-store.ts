import { addFavorite, FavoritesError, getFavorites, removeFavorite, syncFavorites } from "./api";

type FavoriteIssue = "reauthorization_required" | "permission_denied" | "load_failed" | "write_failed";
type Snapshot = { ids: string[]; saved: Set<string>; loading: boolean; ready: boolean; issue: FavoriteIssue | null };
type Dependencies = {
  read: (signal: AbortSignal) => Promise<string[]>;
  sync: (signal: AbortSignal) => Promise<string[]>;
  add: (id: string, signal: AbortSignal) => Promise<void>;
  remove: (id: string, signal: AbortSignal) => Promise<void>;
};

// Each user owns a store. Reads preserve intervening edits; a failed write rolls
// back only its own project, so concurrent operations cannot erase each other.
export class FavoritesStore {
  private snapshot: Snapshot = { ids: [], saved: new Set(), loading: false, ready: false, issue: null };
  private listeners = new Set<() => void>();
  private dependencies: Dependencies;
  private epoch = 0;
  private revision = 0;
  private initialized = false;
  private changes = new Map<string, { revision: number; saved: boolean }>();
  private writes = new Map<string, AbortController>();
  private readRequest: { promise: Promise<void>; controller: AbortController } | null = null;

  constructor(private userId: string | null, dependencies: Partial<Dependencies> = {}) {
    this.dependencies = { read: getFavorites, sync: syncFavorites, add: addFavorite, remove: removeFavorite, ...dependencies };
  }

  getSnapshot = () => this.snapshot;
  subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    return () => { this.listeners.delete(listener); };
  };
  private publish(update: Partial<Snapshot>) {
    this.snapshot = { ...this.snapshot, ...update };
    for (const listener of this.listeners) listener();
  }
  private replace(ids: string[]) {
    const unique = [...new Set(ids)];
    this.publish({ ids: unique, saved: new Set(unique) });
  }
  private change(id: string, saved: boolean, position = 0) {
    this.changes.set(id, { revision: ++this.revision, saved });
    const ids = this.snapshot.ids.filter((value) => value !== id);
    if (saved) ids.splice(Math.max(0, position), 0, id);
    this.replace(ids);
  }
  private merge(ids: string[], startedAt: number) {
    const result = [...new Set(ids)];
    for (const [id, change] of this.changes) {
      if (change.revision <= startedAt && !this.writes.has(id)) continue;
      const index = result.indexOf(id);
      if (!change.saved && index !== -1) result.splice(index, 1);
      else if (change.saved && index === -1) result.unshift(id);
    }
    this.replace(result);
  }

  initialize = (): Promise<void> => {
    if (this.initialized) return this.readRequest?.promise ?? Promise.resolve();
    this.initialized = true;
    return this.refresh();
  };

  refresh = (): Promise<void> => {
    if (!this.userId) return Promise.resolve();
    if (this.readRequest) return this.readRequest.promise;
    const epoch = this.epoch;
    const startedAt = this.revision;
    const controller = new AbortController();
    this.publish({ loading: true, issue: null });
    const promise = Promise.resolve().then(async () => {
      // Publish stored favorites before attempting GitHub synchronization.
      for (const load of [this.dependencies.read, this.dependencies.sync]) {
        if (epoch !== this.epoch) return;
        const ids = await load(controller.signal);
        if (epoch !== this.epoch) return;
        this.merge(ids, startedAt);
        this.publish({ ready: true });
      }
    }).catch((error: unknown) => {
      if (epoch !== this.epoch) return;
      this.publish({ issue: error instanceof FavoritesError && error.reason === "reauthorization_required"
        ? "reauthorization_required" : "load_failed" });
    }).finally(() => {
      if (epoch === this.epoch) this.publish({ loading: false });
      if (this.readRequest?.promise === promise) {
        this.readRequest = null;
        for (const id of this.changes.keys()) if (!this.writes.has(id)) this.changes.delete(id);
      }
    });
    this.readRequest = { promise, controller };
    return promise;
  };

  toggle = async (id: string): Promise<boolean> => {
    // Ignore repeated clicks until this project's current write has finished.
    if (!this.userId || this.writes.has(id)) return false;
    const epoch = this.epoch;
    const wasSaved = this.snapshot.saved.has(id);
    const position = this.snapshot.ids.indexOf(id);
    const controller = new AbortController();
    this.writes.set(id, controller);
    this.publish({ issue: null });
    this.change(id, !wasSaved);
    try {
      await (wasSaved ? this.dependencies.remove(id, controller.signal) : this.dependencies.add(id, controller.signal));
      if (epoch !== this.epoch) return false;
      // Reads started during this write must preserve its confirmed result too.
      this.changes.set(id, { revision: ++this.revision, saved: !wasSaved });
      return true;
    } catch (error) {
      if (epoch !== this.epoch) return false;
      this.change(id, wasSaved, position);
      this.publish({ issue: error instanceof FavoritesError && error.reason === "permission_denied"
        ? "permission_denied" : "write_failed" });
      return false;
    } finally {
      if (this.writes.get(id) === controller) {
        this.writes.delete(id);
        if (!this.readRequest) this.changes.delete(id);
      }
    }
  };

  cancel = () => {
    ++this.epoch;
    this.readRequest?.controller.abort();
    for (const controller of this.writes.values()) controller.abort();
    this.readRequest = null;
    this.writes.clear();
    this.changes.clear();
    this.initialized = false;
    this.publish({ ids: [], saved: new Set(), loading: false, ready: false, issue: null });
  };
}
