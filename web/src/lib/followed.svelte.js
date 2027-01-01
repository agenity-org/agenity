// Answers of the daemon that the page keeps up to date while somebody looks at them. The stream of events
// says that there is news, and the page asks again; an answer that is the same as before draws nothing
// anew. What was known stays when an answer does not come, and the page goes on asking. That there is no line at all
// is said once above the page (WsTopLine), so it is no trouble here.
import { NO_ANSWER } from './answer.js';
import { isCut } from './line.svelte.js';

const REST = 300; // news comes in heaps
const POLL = 60_000; // for a stream that broke

const all = new Set();
/** There is news in some project. */
export const newsForAll = () => { for (const news of all) news(); };

/** A kind of answers, each by its address. */
export function followed() {
  let known = $state.raw({});
  const at = new Map(); // by address: { by, tag, timer, reads, tries, next }
  const put = (path, now) => { known = { ...known, [path]: { ...known[path], ...now } }; };

  async function read(path, f) {
    if (f.reads) { f.again = true; return f.reads; }
    clearTimeout(f.timer);
    f.again = false;
    f.reads = (async () => {
      try {
        const r = await fetch(path).catch(() => { throw new Error(NO_ANSWER); });
        const tag = r.headers.get('etag') ?? '';
        if (!r.ok && r.status >= 502 && !r.headers.get('content-type')?.includes('json')) throw new Error(NO_ANSWER);
        if (!r.ok) { put(path, { failed: (await r.json().catch(() => null))?.error || NO_ANSWER, status: r.status }); f.tag = ''; f.tries++; return; }
        if (tag && tag === f.tag) r.body?.cancel();
        const value = tag && tag === f.tag ? known[path].value : await r.json().catch(() => { throw new Error(NO_ANSWER); });
        f.tag = tag;
        f.tries = 0;
        put(path, { value, at: Date.now(), failed: '', status: r.status });
        for (const goes of f.next.splice(0)) goes();
      } catch (e) {
        f.tries++;
        const cut = e.message === NO_ANSWER && await isCut();
        if (!cut) put(path, { failed: e.message, status: 0 });
        else if (known[path]) put(path, { failed: '' });
      }
    })();
    await f.reads;
    f.reads = null;
    if (f.by) soon(path, f, f.again ? REST : f.tries ? Math.min(POLL, 3000 * 2 ** (f.tries - 1)) : POLL);
  }
  function soon(path, f, ms) { clearTimeout(f.timer); f.timer = setTimeout(() => read(path, f), ms); }
  // An answer that is on its way can be from before the news, so then the page asks once more.
  all.add(() => { for (const [path, f] of at) if (f.reads) f.again = true; else if (f.by) soon(path, f, REST); });

  return {
    /** { value, at, failed, status }: the answer, when it came, and why there is no newer one. null before the first. */
    of: (path) => known[path] ?? null,
    /** Keeps an answer up to date until the returned function is called. */
    follow(path) {
      if (!path) return () => {};
      const f = at.get(path) ?? { by: 0, tag: '', timer: 0, reads: null, tries: 0, next: [] };
      at.set(path, f);
      if (f.by++ === 0) read(path, f);
      return () => { if (--f.by === 0) clearTimeout(f.timer); }; // what is known stays for the next time
    },
    /** Waits until the last answer is a good one: at once when it is. */
    good: (path) => (known[path]?.failed && at.has(path) ? new Promise((goes) => at.get(path).next.push(goes)) : Promise.resolve()),
    /** Asks now. Whoever waits for it has an answer that was asked for after this moment. */
    async again(path) {
      const f = at.get(path);
      if (!f) return;
      f.tries = 0;
      if (f.reads) await f.reads;
      await read(path, f);
    },
  };
}
