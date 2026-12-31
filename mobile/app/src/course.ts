// The courses of the projects that the app shows: how each stood at every moment (web/src/lib/course.js, docs/adr/0037).
// The daemon counts, the app only looks up. What was known stays when an answer does not come.
import { useEffect, useSyncExternalStore } from 'react';
import { unpack } from '../../../web/src/lib/course.js';
import { memory } from './memory';
import { askText, onLeave, onNews, Refusal, state, subscribe as onStore } from './store';

export type Course = ReturnType<typeof unpack>;
/** old: this Agenity has no courses yet. failed: why there is no newer one. kept: it is from before the app was started. */
export type Known = { course?: Course; at: number; failed: string; old?: boolean; kept?: boolean };

const REST = 300, POLL = 60_000; // news comes in heaps; and a line can lose some
const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;

let all: Record<string, Known> = {};
const ears = new Set<() => void>();
const subscribe = (ear: () => void) => { ears.add(ear); return () => { ears.delete(ear); }; };
const put = (team: string, now: Partial<Known>) => { all = { ...all, [team]: { ...(all[team] ?? { at: 0, failed: '' }), ...now } }; for (const ear of ears) ear(); };

type Follow = { by: number; text: string; timer?: ReturnType<typeof setTimeout>; reads: boolean; again: boolean; tries: number };
const followed = new Map<string, Follow>();
const soon = (team: string, f: Follow, ms: number) => { clearTimeout(f.timer); f.timer = setTimeout(() => read(team, f), ms); };

// The courses that one has looked at last stand there at the next start. They can be large, so they are kept when the app
// goes away, and the first time.
const MOST = 3;
type Last = Record<string, { text: string; at: number }>;
let last: Last | null = null;
function remember(team: string) {
  if (!team || all[team]) return;
  last ??= state().phase === 'ready' ? memory.read<Last>('courses') ?? {} : {};
  const { [team]: was, ...others } = last;
  if (!was) return;
  try { all = { ...all, [team]: { course: unpack(JSON.parse(was.text)), at: was.at, failed: '', kept: true } }; } catch { last = others; /* of an older app: it asks */ }
}
function keep() {
  if (state().phase !== 'ready') return;
  for (const [team, f] of followed) if (f.text && all[team]?.at) last = { ...last, [team]: { text: f.text, at: all[team].at } };
  last = Object.fromEntries(Object.entries(last ?? {}).sort(([, a], [, b]) => b.at - a.at).slice(0, MOST));
  memory.write('courses', last);
}
onLeave(keep);

async function read(team: string, f: Follow) {
  if (f.reads) { f.again = true; return; }
  clearTimeout(f.timer);
  f.reads = true; f.again = false;
  try {
    const text = await askText('GET', `/teams/${encodeURIComponent(team)}/course?zone=${encodeURIComponent(zone)}`);
    const first = !f.text;
    if (text !== f.text) { const course = unpack(JSON.parse(text)); f.text = text; put(team, { course, at: Date.now(), failed: '', old: false, kept: false }); }
    else put(team, { at: Date.now(), failed: '', kept: false });
    if (first) keep();
    f.tries = 0;
  } catch (e) {
    f.tries++;
    if (e instanceof Refusal && e.status === 404) put(team, { old: true, failed: '', kept: false });
    else put(team, { failed: (e instanceof Error ? e.message : String(e)).replace(/^Error: /, '') });
  } finally {
    f.reads = false;
    if (f.by) soon(team, f, f.again ? REST : f.tries ? Math.min(POLL, 3000 * 2 ** (f.tries - 1)) : POLL);
  }
}

/** Keeps the course of a project up to date until the returned function is called. */
export function follow(team: string) {
  remember(team);
  const f = followed.get(team) ?? { by: 0, text: (all[team]?.kept && last?.[team]?.text) || '', reads: false, again: false, tries: 0 };
  followed.set(team, f);
  if (f.by++ === 0) read(team, f);
  return () => { if (--f.by === 0) clearTimeout(f.timer); }; // what is known stays for the next time
}
export function askAgain(team: string) { const f = followed.get(team); if (f) { f.tries = 0; return read(team, f); } }
const everything = (ms: number) => { for (const [team, f] of followed) if (f.by) soon(team, f, ms); };

onNews((kind) => { if (kind === 'course') everything(REST); });
let up = false;
onStore(() => { // news can have come while the line was away, and another Agenity knows other projects
  const is = state();
  if (is.phase === 'new' && (last || Object.keys(all).length)) { all = {}; last = null; for (const f of followed.values()) f.text = ''; }
  if ((is.line.state === 'up') !== up && (up = !up)) everything(0);
});

/** Undefined before the first answer. */
export function useCourse(team: string): Known | undefined {
  useEffect(() => (team ? follow(team) : undefined), [team]);
  const known = () => { remember(team); return all[team]; };
  return useSyncExternalStore(subscribe, known, known);
}
