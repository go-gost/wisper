import { GoBackend } from '../api/backend';
import type { Entrypoint, EntrypointCreateRequest } from '../api/types';
import { subscribe as subscribeSettings } from './settings-store';

// ─── State ───────────────────────────────────────────────────────────────────

let entrypoints: Entrypoint[] = [];
let loading = false;
const listeners = new Set<() => void>();
const backend = new GoBackend();

// Refresh cached entrypoint data when settings change (e.g. entrypoint domain),
// so that URLs derived from config stay up to date.
subscribeSettings(() => {
  refresh();
});

// ─── Public API ──────────────────────────────────────────────────────────────

export function getEntrypoints(): Entrypoint[] {
  return entrypoints;
}

export function isLoading(): boolean {
  return loading;
}

export function subscribe(fn: () => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

function notify(): void {
  for (const fn of listeners) {
    fn();
  }
}

export async function refresh(): Promise<void> {
  loading = true;
  notify();
  try {
    entrypoints = await backend.listEntrypoints();
  } catch {
    // Keep existing list on error (including a timed-out fetch while the
    // device switches networks): never leave loading pinned.
  } finally {
    loading = false;
    notify();
  }
}

export async function create(req: EntrypointCreateRequest): Promise<Entrypoint> {
  const ep = await backend.createEntrypoint(req);
  entrypoints = [...entrypoints, ep];
  notify();
  return ep;
}

export async function update(id: string, req: EntrypointCreateRequest): Promise<Entrypoint> {
  const ep = await backend.updateEntrypoint(id, req);
  entrypoints = entrypoints.map(x => (x.id === id ? ep : x));
  notify();
  return ep;
}

export async function remove(id: string): Promise<void> {
  await backend.deleteEntrypoint(id);
  entrypoints = entrypoints.filter(x => x.id !== id);
  notify();
}

/** Apply a tungo split edit immediately, then refresh the full snapshot. */
export async function updateEntrypointRules(id: string, rules: string[]): Promise<Entrypoint> {
  const ep = await backend.updateEntrypointRules(id, rules);
  entrypoints = entrypoints.map(x => (x.id === id ? ep : x));
  notify();
  await refresh();
  return ep;
}

/** Switch a running tungo split's active rule group live. */
export async function switchEntrypointRuleGroup(id: string, name: string): Promise<Entrypoint> {
  const ep = await backend.switchEntrypointRuleGroup(id, name);
  entrypoints = entrypoints.map(x => (x.id === id ? ep : x));
  notify();
  await refresh();
  return ep;
}

export async function start(id: string): Promise<void> {
  await backend.startEntrypoint(id);
  await refresh();
}

export async function stop(id: string): Promise<void> {
  await backend.stopEntrypoint(id);
  await refresh();
}

export async function toggleFavorite(id: string): Promise<void> {
  const idx = entrypoints.findIndex(x => x.id === id);
  if (idx === -1) return;

  const current = entrypoints[idx].favorite;
  entrypoints = entrypoints.map(x => (x.id === id ? { ...x, favorite: !current } : x));
  notify();

  try {
    const ep = await backend.getEntrypoint(id);
    entrypoints = entrypoints.map(x => (x.id === id ? ep : x));
  } catch {
    entrypoints = entrypoints.map(x => (x.id === id ? { ...x, favorite: current } : x));
  }
  notify();
}

export function applyStats(statsList: Entrypoint[]): void {
  for (const s of statsList) {
    entrypoints = entrypoints.map(e =>
      e.id === s.id
        ? {
            ...e,
            entrypoint: s.entrypoint,
            stats: s.stats,
            status: s.status,
            error: s.error,
            // A p2p entrypoint's path changes under the UI's feet: without
            // this the transport badge would only move on a full refresh.
            peer_transport: s.peer_transport,
            // The peer's transport round-trip numbers ride the same poll as
            // the badge they sit next to, so they must be copied too —
            // otherwise the number would blink away between full refreshes.
            peer_rtt_ms: s.peer_rtt_ms,
            peer_rtt_live: s.peer_rtt_live,
            peer_rto_ms: s.peer_rto_ms,
            peer_rttvar_ms: s.peer_rttvar_ms,
            peer_kcp_live: s.peer_kcp_live,
            // The LANs this spoke's hub approved. They travel on the same
            // polling path, so a poll must not drop them: the routes row would
            // blink away between full refreshes.
            lan_routes: s.lan_routes,
          }
        : e,
    );
  }
  notify();
}

/** Reset cumulative traffic stats for an entrypoint. */
export async function resetStats(id: string, kind?: string): Promise<void> {
  await backend.resetStats(id, true, kind);
  await refresh();
}
