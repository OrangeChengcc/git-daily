import { getRepositoryStar, RepositoryStarError, starRepository } from "./star-api";

export const STAR_STATUS_TTL = 5 * 60_000;
export type StarState = "idle" | "checking" | "ready" | "saving" | "error" | "login" | "permission" | "origin" | "limited";
export type StarSnapshot = {
  state: StarState;
  starred: boolean | null;
  checkedAt: number | null;
  retryAt: number;
};

const initialSnapshot: StarSnapshot = { state: "idle", starred: null, checkedAt: null, retryAt: 0 };
type Dependencies = {
  read: (signal: AbortSignal) => Promise<boolean>;
  write: (signal: AbortSignal) => Promise<void>;
  now: () => number;
  onStarred: () => void;
};

// One store per authenticated user, owned by the persistent root provider.
// Sharing pending requests also lets a page unmount without canceling another
// page's query. Account changes cancel and discard the entire old store.
export class RepositoryStarStore {
  private snapshot = initialSnapshot;
  private listeners = new Set<() => void>();
  private epoch = 0;
  private readRequest: { promise: Promise<boolean>; controller: AbortController } | null = null;
  private writeRequest: { promise: Promise<void>; controller: AbortController } | null = null;
  private dependencies: Dependencies;

  constructor(private userId: string | null, dependencies: Partial<Dependencies> = {}) {
    this.dependencies = { read: getRepositoryStar, write: starRepository, now: Date.now, onStarred: () => {}, ...dependencies };
  }

  getSnapshot = () => this.snapshot;
  subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    return () => { this.listeners.delete(listener); };
  };
  private publish(snapshot: StarSnapshot) {
    this.snapshot = snapshot;
    for (const listener of this.listeners) listener();
  }
  private confirm(starred: boolean) {
    this.publish({ state: "ready", starred, checkedAt: this.dependencies.now(), retryAt: 0 });
  }
  private failure(error: unknown) {
    let state: StarState = "error";
    let retryAt = 0;
    if (error instanceof RepositoryStarError) {
      if (error.status === 429) { state = "limited"; retryAt = this.dependencies.now() + error.retryAfter * 1000; }
      else if (error.status === 401) state = "login";
      else if (["github_reauthorization_required", "github_permission_required"].includes(error.code || "")) state = "permission";
      else if (error.code === "origin_rejected") state = "origin";
    }
    // An unavailable query is unknown, never a cached false result.
    this.publish({ state, starred: null, checkedAt: null, retryAt });
  }
  private assertCurrent(epoch: number) {
    if (epoch !== this.epoch) throw new DOMException("Star request superseded", "AbortError");
  }

  private load(): Promise<boolean> {
    if (!this.userId) return Promise.reject(new RepositoryStarError(401, "login_required"));
    const now = this.dependencies.now();
    const { checkedAt, starred, retryAt } = this.snapshot;
    if (checkedAt !== null && starred !== null && now >= checkedAt && now - checkedAt < STAR_STATUS_TTL) {
      return Promise.resolve(starred);
    }
    if (this.readRequest) return this.readRequest.promise;
    if (retryAt > now) return Promise.reject(new RepositoryStarError(429, "github_rate_limited", Math.ceil((retryAt - now) / 1000)));
    const epoch = this.epoch;
    const controller = new AbortController();
    this.publish({ ...this.snapshot, state: "checking", retryAt: 0 });
    const promise = Promise.resolve().then(() => {
      this.assertCurrent(epoch);
      return this.dependencies.read(controller.signal);
    }).then((value) => {
      this.assertCurrent(epoch);
      this.confirm(value);
      return value;
    }).catch((error: unknown) => {
      if (epoch === this.epoch) this.failure(error);
      throw error;
    }).finally(() => { if (this.readRequest?.promise === promise) this.readRequest = null; });
    this.readRequest = { promise, controller };
    return promise;
  }

  check = (): Promise<boolean> => this.writeRequest ? this.writeRequest.promise.then(() => true) : this.load();

  star = (): Promise<void> => {
    if (this.writeRequest) return this.writeRequest.promise;
    if (!this.userId) return Promise.reject(new RepositoryStarError(401, "login_required"));
    const epoch = this.epoch;
    const controller = new AbortController();
    const promise = Promise.resolve().then(async () => {
      this.assertCurrent(epoch);
      // Reuse a fresh status; recheck an expired/failed read before any write.
      const alreadyStarred = await this.load();
      this.assertCurrent(epoch);
      if (alreadyStarred) return;
      this.publish({ ...this.snapshot, state: "saving" });
      await this.dependencies.write(controller.signal);
      this.assertCurrent(epoch);
      this.confirm(true);
      this.dependencies.onStarred();
    }).catch((error: unknown) => {
      if (epoch === this.epoch && this.snapshot.state !== "limited") this.failure(error);
      throw error;
    }).finally(() => { if (this.writeRequest?.promise === promise) this.writeRequest = null; });
    this.writeRequest = { promise, controller };
    return promise;
  };

  clearExpiredLimit = () => {
    if (this.snapshot.state === "limited" && this.dependencies.now() >= this.snapshot.retryAt) {
      this.publish({ ...this.snapshot, state: "idle", retryAt: 0 });
    }
  };

  cancel = () => {
    ++this.epoch;
    this.readRequest?.controller.abort();
    this.writeRequest?.controller.abort();
    this.readRequest = null;
    this.writeRequest = null;
    this.publish(initialSnapshot);
  };
}
