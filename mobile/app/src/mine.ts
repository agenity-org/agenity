// What is the person's own (docs/adr/0042): the sentences that agents have noted of them, and what they kept for themselves.
// It lies locked at Agenity, so the phone writes none of it down: it is read when it is looked at, and is gone with the app.
import { useFocusEffect } from 'expo-router';
import { useCallback, useSyncExternalStore } from 'react';
import { ask, onNews, Refusal, state, subscribe as onStore } from './store';

export type Thing = {
  id: string; kind: 'said' | 'kept'; text: string; project?: string; team?: string; message?: string; from?: string; at: string; changed?: string;
  files?: { name: string; size?: number }[]; chat?: string; // the chat in which it was said or shown, while that is there
};
export type All = { things: Thing[]; place?: string; off?: boolean; shared?: string[] | null; several?: boolean };
export type Found = { results: { id: string; text: string; parts?: { text: string; hit?: boolean }[] }[]; near?: Found['results'] };
export type Receipt = { things: number; files: number; stays?: string[] };
/** saved: they have just written a sentence, and read so. old: this Agenity has none of it yet. */
type Known = { has: All | null; trouble: string; old: boolean; saved: boolean };

const NOTHING: Known = { has: null, trouble: '', old: false, saved: false };
let now = NOTHING;
const ears = new Set<() => void>();
const change = (part: Partial<Known>) => { now = { ...now, ...part }; for (const ear of ears) ear(); };
const subscribe = (ear: () => void) => { ears.add(ear); return () => { ears.delete(ear); }; };
export const useMine = () => useSyncExternalStore(subscribe, () => now, () => now);
export const wordsOf = (e: unknown) => (e instanceof Error ? e.message : String(e)).replace(/^Error: /, '');

// One reading at a time. What is new while it runs leads to one more, and its promise is kept only then.
let reads: Promise<void> | null = null, again = false, watched = 0;
export function loadMine(): Promise<void> {
  if (reads) { again = true; return reads; }
  reads = (async () => {
    do {
      again = false;
      try { change({ has: await ask<All>('GET', '/mine'), trouble: '', old: false }); }
      catch (e) { change(e instanceof Refusal && e.status === 404 ? { has: null, trouble: '', old: true } : { trouble: wordsOf(e) }); }
    } while (again);
    reads = null;
  })();
  return reads;
}
/** Kept up to date while a screen that shows it is in front. */
export const useMineWatched = () => useFocusEffect(useCallback(() => { watched++; loadMine(); return () => { watched--; }; }, []));
onNews((kind) => { if (watched && kind === 'chats') loadMine(); });
let up = false;
onStore(() => {
  const is = state();
  if (is.phase === 'new' && now !== NOTHING) change(NOTHING);
  if ((is.line.state === 'up') !== up && (up = !up) && watched) loadMine();
});

const at = (id: string) => `/mine/${encodeURIComponent(id)}`;
/** What went wrong comes as an error in words, and then nothing has changed. */
async function does<T>(method: string, path: string, body?: object) {
  const got = await ask<T>(method, path, body);
  await loadMine();
  return got;
}
export const find = (q: string) => ask<Found>('GET', `/mine/search?q=${encodeURIComponent(q)}&limit=20`);
export const note = (text: string, team: string) => does<Thing>('POST', '/mine', { text, team });
export const alter = (id: string, what: { text?: string; team?: string }) => does<Thing>('PATCH', at(id), what);
export const forget = (id: string) => does<Receipt>('DELETE', at(id));
export const offTheRecord = (off: boolean) => does('PUT', '/mine/off-the-record', { off });
/** They read that a sentence is saved where they come back to. */
export const says = (saved: boolean) => { if (saved !== now.saved) change({ saved }); };
