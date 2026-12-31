// The courses of the projects that the page shows (course.js), kept in memory and up to date. The
// daemon says in the stream of events that there is news, and the page asks for what is new behind what it
// has; when that is nothing, the answer is empty. What was known stays when an answer does not come. That there is no line at all is said
// once above the page (WsTopLine), so it is no trouble here.
import { unpack } from './course.js';
import { NO_ANSWER } from './answer.js';
import { isCut } from './line.svelte.js';
import { ask } from './setup.js';

const REST = 300; // news comes in heaps
const POLL = 60_000; // for a stream that broke
const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;

let all = $state.raw({});
const followed = new Map(); // by team: { by, tag, timer, reads, tries, came, news }

/** { course, at, failed }: the course, when it came, and why there is no newer one. null before the first answer. */
export const courseOf = (team) => all[team] ?? null;
const put = (team, now) => { all = { ...all, [team]: { ...all[team], ...now } }; };

/** Keeps the course of a project up to date until the returned function is called. */
export function follow(team) {
  if (!team) return () => {};
  const f = followed.get(team) ?? { by: 0, tag: '', timer: 0, reads: false, tries: 0, came: -POLL, news: false };
  followed.set(team, f);
  const rests = f.news ? 0 : POLL - (performance.now() - f.came); // from one place to the next nobody follows it for a moment
  if (f.by++ === 0) { if (rests > 0) soon(team, f, rests); else read(team, f); }
  return () => { if (--f.by === 0) clearTimeout(f.timer); }; // what is known stays for the next time
}

/** There is news in some project. An answer that is on its way can be from before it, so then the page asks once more. */
export function courseNews() {
  for (const [team, f] of followed) {
    if (f.reads) f.again = true;
    else if (f.by) soon(team, f, REST);
    else f.news = true;
  }
}
export function askAgain(team) { const f = followed.get(team); if (f) { f.tries = 0; return read(team, f); } }

function soon(team, f, ms) { clearTimeout(f.timer); f.timer = setTimeout(() => read(team, f), ms); }

async function read(team, f) {
  if (f.reads) { f.again = true; return; }
  clearTimeout(f.timer);
  f.reads = true;
  f.again = f.news = false;
  try {
    const had = f.whole ? null : all[team]?.course, asks = new URLSearchParams({ zone, ...(had?.mark && { since: had.mark }) });
    const r = await fetch(`/api/v1/teams/${encodeURIComponent(team)}/course?${asks}`, had && f.tag ? { headers: { 'If-None-Match': f.tag } } : undefined).catch(() => null);
    if (r?.status === 304) put(team, { at: Date.now(), failed: '' });
    else if (r?.ok) { put(team, { course: unpack(await r.json(), had), at: Date.now(), failed: '' }); f.tag = r.headers.get('etag') ?? ''; f.whole = false; }
    else throw new Error((await r?.json().catch(() => null))?.error || NO_ANSWER);
    f.tries = 0;
    f.came = performance.now();
  } catch (e) {
    if (e instanceof RangeError) { f.whole = f.again = true; return; } // it goes on from something else than what the page has
    f.tries++;
    const why = e instanceof TypeError || e instanceof SyntaxError ? NO_ANSWER : e.message;
    if (why !== NO_ANSWER || !(await isCut())) put(team, { failed: why });
    else if (all[team]) put(team, { failed: '' });
  } finally {
    f.reads = false;
    if (f.by) soon(team, f, f.again ? REST : f.tries ? Math.min(POLL, 3000 * 2 ** (f.tries - 1)) : POLL);
  }
}

/** Says how the person wants the sprints of a project: `hours` 0 is without. They end by the clock of this device. */
export const wants = (team, hours) => ask(`/teams/${encodeURIComponent(team)}/flow`, 'POST', hours ? { hours, zone } : { off: true });
