// Where in the page the person is, and how they get elsewhere. The address of the browser is the only place that knows it: every view reads it here, a link
// is a plain <a href={to('board')}>, and the way back is the one of the browser.
import { PLACES, lead, read, write } from './address.js';

export const to = write;

const HOME = { place: 'home', what: '', part: '' };
let now = $state.raw(HOME), under = $state.raw(HOME), project = $state('');
let entry = 0; // the entry of the history one is at; a new one gets the next number
let last = 0;

export const here = {
  /** The place, what it names, and which part of that. */
  get place() { return now.place; }, get what() { return now.what; }, get part() { return now.part; },
  /** The place that fills the page. Another one can lie over it: new work, a ticket, a document. */
  get under() { return under; }, get over() { return PLACES[now.place].over ? now : null; },
  /** Which name in the bar is lit. */
  get lit() { return PLACES[under.place].bar; },
  /** The project in the address, '' for none in particular. */
  get project() { return project; },
};

/** Reads the address again, after somebody else has changed it. */
function look() {
  let is = read(location.hash);
  if (!is) { is = lead(location.hash); history.replaceState(history.state, '', write(is.place, is.what, is.part)); }
  if (typeof history.state?.entry === 'number') { entry = history.state.entry; last = Math.max(last, entry); } else { entry = ++last; history.replaceState({ ...history.state, entry }, ''); }
  if (JSON.stringify(is) !== JSON.stringify(now)) now = is;
  if (!PLACES[is.place].over) { if (JSON.stringify(is) !== JSON.stringify(under)) under = is; }
  project = new URL(location.href).searchParams.get('project') ?? '';
}

/** Goes to a place: go(to('agent', 'tester')). replace: the way back does not lead through where one is now. */
export function go(address, { replace = false } = {}) {
  if (address === location.hash) return;
  if (replace) history.replaceState(history.state, '', address);
  else history.pushState({ entry: ++last }, '', address);
  look();
}

/** Away from what lies over the page: back where it was opened, else to the place below it. */
export function away() {
  if (!here.over) return;
  if (history.state?.over) history.back();
  else go(write(under.place, under.what, under.part), { replace: true });
}
/** Opens what lies over the page, so that away() leads back. */
export function open(address) {
  if (address === location.hash) return;
  history.pushState({ entry: ++last, over: true }, '', address);
  look();
}

/** Another project, '' for all of them. */
export function chooseProject(name, { replace = false } = {}) {
  const url = new URL(location.href);
  if ((url.searchParams.get('project') ?? '') === name) return;
  if (name) url.searchParams.set('project', name); else url.searchParams.delete('project');
  if (replace) history.replaceState(history.state, '', url); else history.pushState({ entry: ++last }, '', url);
  look();
}

/** Follows the address of the browser. Returns what ends that. */
export function followAddress() {
  const url = new URL(location.href);
  // What opened something before 0.38: the way back from a sign-in at a Git server (lib/git.js).
  const settings = url.searchParams.get('settings');
  if (settings) { url.searchParams.delete('settings'); url.hash = write('settings', settings); history.replaceState(history.state, '', url); }
  last = Math.max(0, ...Object.keys(places).map((k) => parseInt(k, 10)).filter(Number.isFinite), history.state?.entry ?? 0);
  look();
  under = PLACES[now.place].over ? { place: PLACES[now.place].over, what: '', part: '' } : now;
  window.addEventListener('popstate', look);
  window.addEventListener('pagehide', keepPlaces);
  return () => { window.removeEventListener('popstate', look); window.removeEventListener('pagehide', keepPlaces); };
}

// ---- how far down one was ----
const KEY = 'ws-places';
const places = (() => { try { return JSON.parse(sessionStorage.getItem(KEY)) || {}; } catch { return {}; } })();
function keepPlaces() { try { sessionStorage.setItem(KEY, JSON.stringify(Object.fromEntries(Object.entries(places).slice(-60)))); } catch {} }

/**
 * An attachment for whatever scrolls: {@attach stays('home')}. Who goes back finds it as far down as they left it. What it shows can come
 * later than the place, so it goes there as soon as there is enough of it, until the person scrolls themselves.
 */
export const stays = (name) => (node) => {
  const key = `${entry} ${name}`, want = places[key] || 0;
  let waits = want > 0;
  const goes = () => {
    if (!waits) return;
    node.scrollTop = want;
    if (Math.abs(node.scrollTop - want) < 2) end();
  };
  const grows = new ResizeObserver(goes), parts = new MutationObserver(() => { for (const c of node.children) grows.observe(c); goes(); });
  const end = () => { waits = false; grows.disconnect(); parts.disconnect(); clearTimeout(late); };
  const late = setTimeout(() => end(), 5000);
  const own = () => end();
  const says = () => { if (!waits && entry === parseInt(key, 10)) places[key] = Math.round(node.scrollTop); };
  if (waits) { for (const c of node.children) grows.observe(c); parts.observe(node, { childList: true }); goes(); } else end();
  node.addEventListener('scroll', says, { passive: true });
  for (const e of ['wheel', 'touchstart', 'keydown']) node.addEventListener(e, own, { passive: true });
  return () => { end(); node.removeEventListener('scroll', says); for (const e of ['wheel', 'touchstart', 'keydown']) node.removeEventListener(e, own); };
};
