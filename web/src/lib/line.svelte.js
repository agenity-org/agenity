// Whether there is a line to Agenity, for the whole page. Every call says here how it went (calls.js). So the page knows it in one place and says it
// once (WsTopLine), and each place keeps what it knew and goes on by itself. One call that finds nobody is no news yet: the page asks at once, and
// again a second later, before it says anything.
export const LASTS = 900;
const SETTLES = 1200; // so long the page asks for everything anew before it says that the line is there

let away = $state(false), cut = $state(false), at = $state(0);
let last = 0, since = 0, asked = 0, settles = false, timer; // `last`: when Agenity answered last, `since`: the first call after it that found nobody
let doubt = false, again = 0; // a call from before the last answer found nobody. Whether that was it alone, the next answer says
let asks = null;
const back = new Set(), waits = new Set();

export const line = {
  /** The last call found nobody. It can be over in a moment. */
  get away() { return away; },
  /** It is not over: the person is told. */
  get cut() { return cut; },
  /** When Agenity answered last before that. 0: never. */
  get at() { return at; },
};

function known(is) {
  cut = is;
  away = is;
  told(is);
}
function told(is) {
  doubt = false;
  clearTimeout(again);
  again = 0;
  for (const tells of waits) tells(is);
  waits.clear();
}
/** Agenity has answered, whatever it said. */
export function answered() {
  last = Date.now();
  if (!away && doubt) told(false);
  if (!away || settles) return;
  clearTimeout(timer);
  if (!cut) { known(false); return; }
  settles = true;
  timer = setTimeout(() => { settles = false; known(false); }, SETTLES);
  for (const call of [...back]) call();
}
/** A call that began at that moment found nobody. One from before the last answer says nothing, but it is worth a question, and until that is answered
 *  nobody knows whether the line is cut (isCut). */
export function failed(began) {
  const now = Date.now();
  if (began <= last) {
    if (!asks) return;
    doubt = !away;
    again ||= setTimeout(() => { again = 0; asked = Date.now(); asks?.(); }, Math.max(0, asked + LASTS - now));
  } else if (settles) {
    settles = false;
    clearTimeout(timer);
    at = last;
  } else if (!away) {
    away = true;
    since = asked = now;
    timer = setTimeout(() => asks?.(), LASTS + 100);
    asks?.();
  } else if (!cut && now - since >= LASTS) {
    at = last;
    known(true);
  }
}
/** Waits until it is certain whether nobody is there: true when the line is cut, false when it was only this call. */
export const isCut = () => (cut || !(away || doubt) ? Promise.resolve(cut) : new Promise((tells) => waits.add(tells)));

/** What asks whether Agenity is there. Returns what ends that. */
export function askBy(call) { asks = call; return () => { asks = null; if (!away) told(false); }; }
/** Calls it when the line is back after it was cut, so that what stands there is of now. Never after a single call that failed: whoever asks again then
 *  would go round in a circle. Returns what ends that. */
export function onBack(call) { back.add(call); return () => back.delete(call); }
/** Waits for that. */
export const lineBack = () => new Promise((goes) => { const end = onBack(() => { end(); goes(); }); });
