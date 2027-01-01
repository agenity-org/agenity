// Home (GET /api/v1/home, docs/adr/0031): how the projects stand, what waits for the person and what is new. And what the
// person does there: an answer, and a decision that they take back. The daemon counts, the app shows.
import { useFocusEffect } from 'expo-router';
import { useCallback, useSyncExternalStore } from 'react';
import { memory } from './memory';
import { onRest, seen } from './moment';
import { ask, loadChats, onNews, Refusal, state, subscribe as onStore } from './store';

export type Ticket = { number: number; title: string; url?: string };
export type Item = {
  id: string; kind: string; team: string; from: string; text: string; ticket?: number; repo?: string; at: string;
  how?: string; why?: string; choices?: string[]; meanwhile?: string; files?: { name: string; size?: number }[]; where?: string;
};
/** What waits for a yes. What it means is read when it is shown, see Approval. */
export type Waits = { id: string; title: string; from: string; team: string; at: string };
export type Short = { name: string; lead?: string; says: string; for_you: number; at_work: number; to_look_at: number; proven: number; of: number; unit: 'points' | 'tickets'; /** What was left from the first moment until this one, at even distances. */ left?: number[] };
export type Works = { name: string; team: string; lead?: boolean; model?: string; ticket?: Ticket; since?: string; step?: string; at?: string };
export type Rests = { who: string; team: string; why: string; halt?: string; of?: string; most?: number; until?: string };
export type News = { id: string; kind: string; team: string; by?: string; text: string; said?: string; at: string; ticket?: Ticket };
export type Home = Short & {
  all?: boolean; past?: boolean; names: string[]; questions: Item[]; approvals?: Waits[]; look: Item[]; work: Works[]; news: News[]; more_news: number;
  rest?: Rests[]; all_rest?: boolean; since: string; first: boolean; decided: Item[]; projects: Short[]; tickets: string; tickets_read?: string; now: string; guessed: number; kept: number;
};
/**
 * at: when it came. then: the moment that it shows, 0 for now. old: this Agenity has no Home yet. kept: it is from before
 * the app was started, and Agenity has not answered yet.
 */
type Known = { home: Home | null; at: number; then: number; trouble: string; old: boolean; kept: boolean; project: string | null | undefined };

const NOTHING: Known = { home: null, at: 0, then: 0, trouble: '', old: false, kept: false, project: undefined };
let now: Known = NOTHING, began = false;
/** What the phone knew last stands there before anybody is asked. */
function remember() {
  if (began) return;
  began = true;
  const last = state().phase === 'ready' ? memory.read<{ home: Home; at: number; project?: string | null }>('home') : null;
  if (last?.home) now = { ...NOTHING, home: last.home, at: last.at, project: last.project ?? undefined, kept: true };
}
const ears = new Set<() => void>();
const change = (part: Partial<Known>) => { now = { ...now, ...part }; for (const ear of ears) ear(); };
const subscribe = (ear: () => void) => { ears.add(ear); return () => { ears.delete(ear); }; };
const known = () => { remember(); return now; };
export const useHome = () => useSyncExternalStore(subscribe, known, known);

const REST = 3000, VISIT = 60_000; // an agent at work is news many times a second
let asks = false, more = false, last = 0, visited = 0, watched = 0, visits = 0, timer: ReturnType<typeof setTimeout> | undefined;

async function load(): Promise<void> {
  remember();
  clearTimeout(timer);
  if (asks) { more = true; return; }
  asks = true; more = false; last = Date.now();
  const project = now.project, then = seen();
  const query = [project == null ? '' : `project=${encodeURIComponent(project)}`, then ? `at=${encodeURIComponent(new Date(then).toISOString())}` : ''].filter(Boolean).join('&');
  try {
    const home = await ask<Home>('GET', query ? `/home?${query}` : '/home');
    if (now.project === project) {
      change({ home, at: Date.now(), then, trouble: '', old: false, kept: false });
      if (!then) memory.write('home', { home, at: now.at, project });
    }
    // What was new stays so while the person is here. It is a visit only when they see the page.
    if (visits && !then && Date.now() - visited > VISIT) { visited = Date.now(); ask('POST', '/home/visit', { project: home.all ? null : home.name }).catch(() => {}); }
  } catch (e) {
    const gone = e instanceof Refusal && e.status === 404;
    if (gone && project != null) { asks = false; return choose(null); } // that project is not there any more
    change(gone ? { old: true, kept: false } : { trouble: (e instanceof Error ? e.message : String(e)).replace(/^Error: /, '') });
  }
  asks = false;
  if (seen() !== then || now.project !== project) return load();
  if (more) soon();
}
function soon() {
  if (seen() || now.old) return; // what is over does not change, and an old Agenity has none
  clearTimeout(timer);
  timer = setTimeout(load, Math.max(0, last + REST - Date.now()));
}
/** Another project, null for all of them. What was shown of the one before is not shown as this one's. */
export function choose(project: string | null) { change({ project, home: null, trouble: '', kept: false }); return now.old ? undefined : load(); }
export const loadHome = load;

/** Kept up to date while a screen that needs it is in front. It is a visit only where the person sees all of it. */
export function useHomeWatched(visit: boolean) {
  useFocusEffect(useCallback(() => {
    watched++; if (visit) visits++;
    if (!now.old) load();
    return () => { watched--; if (visit) visits--; };
  }, [visit]));
}
onRest(() => { if (watched && !now.old) load(); });
onNews((kind) => { if (watched && (kind === 'chats' || kind === 'course')) soon(); });
let up = false;
onStore(() => {
  const is = state();
  if (is.phase === 'new' && now.home) change(NOTHING);
  if ((is.line.state === 'up') !== up && (up = !up) && watched) load();
});

/** Both return why it did not go out, "" when it did. */
async function post(id: string, what: string, text: string) {
  try { await ask('POST', `/for-you/${encodeURIComponent(id)}/${what}`, { text, zone: -new Date().getTimezoneOffset() }); return ''; }
  catch (e) { return (e instanceof Error ? e.message : String(e)).replace(/^Error: /, ''); }
  finally { loadChats(); load(); }
}
export const answerIt = (id: string, text: string) => post(id, 'answer', text);
/** Keeps something to look at. With an item also when another device was faster. */
export async function keepIt(id: string, whom: 'project' | 'me' | 'nobody'): Promise<{ item?: Item; error: string }> {
  try { return { item: (await ask<{ item?: Item }>('POST', `/for-you/${encodeURIComponent(id)}/keep`, { for: whom })).item, error: '' }; }
  catch (e) { return { error: (e instanceof Error ? e.message : String(e)).replace(/^Error: /, '') }; }
  finally { loadChats(); load(); }
}
export const takeBack = (id: string) => post(id, 'take-back', '');
