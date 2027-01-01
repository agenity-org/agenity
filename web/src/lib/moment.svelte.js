// The moment that the whole page shows (docs/adr/0037): now, or one in the past. There is one for all
// views, and it stands in the address as ?at=2026-12-29T06:30:00Z, so that it can be sent and gone back to.
const KEY = 'at';

const moment = $state({ at: read(), moves: false });

function read() {
  if (typeof location === 'undefined' || location.hash.startsWith('#/ticket/')) return 0; // its sheet says what is now
  const at = Date.parse(new URL(location.href).searchParams.get(KEY) ?? '');
  return at > 0 && at < Date.now() ? at : 0;
}
if (typeof window !== 'undefined') window.addEventListener('popstate', () => { moment.at = read(); moment.moves = false; });

/** 0 is now. */
export const seen = () => moment.at;
export const isPast = () => moment.at > 0;
/** The point is in a hand, or the film runs: nothing may come or go above it now, or it would jump away. */
export const moves = () => moment.moves;

/** Shows a time. While somebody drags it does not write each one down: `kept` does that at the end. */
export function goTo(at) { moment.at = at > 0 && at < Date.now() ? Math.floor(at / 1000) * 1000 : 0; moment.moves = true; }
export function backToNow() { goTo(0); kept(); }
/** So many days on or back from what is shown, and never to a time before `first`, when it all began. */
export function daysOn(days, first = 0) { goTo(Math.max(first && first + 1000, (moment.at || Date.now()) + days * 86_400_000)); kept(); }

/** The address gets the moment. The way back leads to now. */
export function kept() {
  moment.moves = false;
  const url = new URL(location.href), was = url.searchParams.get(KEY);
  const is = moment.at ? new Date(moment.at).toISOString().replace('.000Z', 'Z') : null;
  if (was === is) return;
  if (is) url.searchParams.set(KEY, is); else url.searchParams.delete(KEY);
  history[is && !was ? 'pushState' : 'replaceState'](history.state, '', url);
}
