// Where in the page the person is, and how they get elsewhere. The address of the browser is the only place that knows it: every view reads it here, a link
// is a plain <a href={to('board')}>, and the way back is the one of the browser.
import { PLACES, lead, linkIn, read, write } from './address.js';
import { seen } from './moment.svelte.js';

export const to = write;

const HOME = { place: 'home', what: '', part: '' };
let now = $state.raw(HOME), under = $state.raw(HOME), project = $state(''), of = $state(''), agent = $state('');
let began = false;
let entry = 0; // the entry of the history one is at; a new one gets the next number
let last = 0;
let before = null; // where they were before they went to a conversation that fills the page

export const here = {
  /** The place, what it names, and which part of that. */
  get place() { return now.place; }, get what() { return now.what; }, get part() { return now.part; },
  /** The place that fills the page. Another one can lie over it: new work, a ticket, a document. */
  get under() { return under; }, get over() { return PLACES[now.place].over ? now : null; },
  /** Which name in the bar is lit. */
  get lit() { return PLACES[under.place].bar; },
  /** The project of the place, '' for none in particular. */
  get project() { return project; },
  /** The one in the address. A ticket that lies over the place can be of another project, and one of no project says whose repository it is in. */
  get of() { return of; }, get agent() { return agent; },
};

/** Reads the address again, after somebody else has changed it. */
function look() {
  if (linkIn(location.hash)) return; // lib/live.svelte.js reads it, and then the page begins anew without it
  let is = read(location.hash);
  if (!is) { is = lead(location.hash); history.replaceState(history.state, '', write(is.place, is.what, is.part)); }
  if (typeof history.state?.entry === 'number') { entry = history.state.entry; last = Math.max(last, entry); } else { entry = ++last; history.replaceState({ ...history.state, entry }, ''); }
  if (JSON.stringify(is) !== JSON.stringify(now)) now = is;
  if (!PLACES[is.place].over) { if (JSON.stringify(is) !== JSON.stringify(under)) under = is; }
  const url = new URL(location.href);
  if (is.place !== 'ticket' && url.searchParams.has('agent')) { url.searchParams.delete('agent'); history.replaceState(history.state, '', url); }
  agent = url.searchParams.get('agent') ?? '';
  of = url.searchParams.get('project') ?? '';
  if (is.place !== 'ticket' || !began) project = of; // what lies below a ticket stays as it was
  if (is.place !== 'talk') before = { ...is, of, agent };
}

/**
 * What the person has in front of them, for somebody to whom they say "that": the place, the project where it is about one, the ticket or the agent, and
 * the moment. In a conversation that fills the page it is what they came from. undefined where nobody knows.
 */
export function inFront() {
  const is = now.place === 'talk' ? before : { ...now, of, agent };
  if (!is) return undefined;
  return {
    place: is.place, before: now.place === 'talk' || undefined, at: seen() ? new Date(seen()).toISOString() : undefined,
    project: OF_PROJECT.includes(is.place) && is.of || undefined, ticket: is.place === 'ticket' ? Number(is.what) || undefined : undefined,
    agent: (is.place === 'agent' ? is.what : is.place === 'ticket' && is.agent) || undefined,
  };
}
const OF_PROJECT = ['home', 'waits', 'state', 'score', 'board', 'ticket', 'room', 'library', 'document'];

/** A tap that wants the link here, and not beside or as a file. */
export const plain = (e) => !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey && e.button === 0;

/** Goes to a place: go(to('agent', 'tester')). replace: the way back does not lead through where one is now. */
export function go(address, { replace = false } = {}) {
  if (address === location.hash) return;
  if (replace) history.replaceState(history.state, '', address);
  else history.pushState({ entry: ++last }, '', address);
  look();
}

/** Away from what lies over the page: back where it was opened, else to the place below it. Its promise says when one is there. */
export function away() {
  if (!here.over) return Promise.resolve();
  if (!history.state?.over) { go(write(under.place, under.what, under.part), { replace: true }); return Promise.resolve(); }
  const there = new Promise((done) => window.addEventListener('popstate', done, { once: true }));
  history.back();
  return there;
}
/** Opens what lies over the page, so that away() leads back. replace: in place of what lies there now. */
export function open(address, { replace = false } = {}) {
  if (new URL(address, location.href).href === location.href) return;
  if (replace) history.replaceState(history.state, '', address);
  else history.pushState({ entry: ++last, over: true }, '', address);
  look();
}

/** Another project, '' for all of them. */
export function chooseProject(name, { replace = false } = {}) {
  const url = new URL(location.href);
  if ((url.searchParams.get('project') ?? '') === name) return;
  if (name) url.searchParams.set('project', name); else url.searchParams.delete('project');
  if (replace) history.replaceState(history.state, '', url); else history.pushState({ entry: ++last }, '', url);
  look();
  project = name;
}

/** Follows the address of the browser. Returns what ends that. */
export function followAddress() {
  const url = new URL(location.href);
  // What opened something before 0.38: the way back from a sign-in at a Git server (lib/git.js).
  const settings = url.searchParams.get('settings');
  if (settings) { url.searchParams.delete('settings'); url.hash = write('settings', settings); history.replaceState(history.state, '', url); }
  last = Math.max(0, ...Object.keys(places).map((k) => parseInt(k, 10)).filter(Number.isFinite), history.state?.entry ?? 0);
  look();
  began = true;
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
