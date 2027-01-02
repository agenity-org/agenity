// Where in the page the person is, and how they get elsewhere. The address of the browser is the only place that knows it: every view reads it here, a link
// is a plain <a href={to('board')}>, and the way back is the one of the browser.
import { PLACES, below, lead, linkIn, read, write } from './address.js';
import { seen } from './moment.svelte.js';

const HOME = { place: 'home', what: '', part: '' };
let now = $state.raw(HOME), under = $state.raw(HOME), project = $state(''), of = $state(''), agent = $state('');
let began = false;
let entry = 0; // the entry of the history one is at; a new one gets the next number
let last = 0;
let before = null; // where they were before they went to a conversation that fills the page

// What a page is searched, sorted or narrowed by stands behind the "?", beside the project and the moment, which hold for every page.
const EVERY = ['project', 'at'];
const COMING = ['agent', 'setup', 'git', 'view', 'team', 'source', 'there', 'token', 'accounts']; // what somebody else put there, and who reads it takes it away
let query = $state.raw({});
const asks = new Proxy({}, { get: (_, name) => (typeof name === 'string' ? query[name] ?? '' : undefined) });
const sorted = (search) => Object.fromEntries([...search].filter(([name]) => !EVERY.includes(name)));

/**
 * The address of a place, for a link. With `asked` it is one of another project, or of a page that is searched already:
 * to('board', '', '', { project: 'shop', epic: '12' }). An empty value takes that name out.
 */
export function to(place, what, part, asked) {
  if (!asked) return write(place, what, part);
  const search = new URLSearchParams(of ? { project: of } : {}), at = seen();
  if (at) search.set('at', new Date(at).toISOString().replace('.000Z', 'Z'));
  for (const [name, value] of Object.entries(asked)) if (value) search.set(name, value); else search.delete(name);
  return `${typeof location === 'undefined' ? '' : location.pathname}${search.size ? `?${search}` : ''}${write(place, what, part)}`;
}

export const here = {
  /** The place, what it names, and which part of that. */
  get place() { return now.place; }, get what() { return now.what; }, get part() { return now.part; },
  /** The tab of the page: the one that the address names, else its first one. */
  get tab() { return under.what || PLACES[under.place].tabs?.[0] || ''; },
  /** What the page is searched by: here.asks.q, '' for what the address does not hold. */
  get asks() { return asks; },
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
  if (!is) {
    const { asks: asked = {}, ...there } = lead(location.hash), at = new URL(location.href);
    is = there;
    at.hash = write(is.place, is.what, is.part);
    for (const [name, value] of Object.entries(asked)) at.searchParams.set(name, value);
    history.replaceState(history.state, '', at);
  }
  if (typeof history.state?.entry === 'number') { entry = history.state.entry; last = Math.max(last, entry); }
  else { entry = ++last; history.replaceState({ ...history.state, entry }, ''); if (began) turns(is, false); } // the browser followed a link by itself
  if (JSON.stringify(is) !== JSON.stringify(now)) now = is;
  if (!PLACES[is.place].over) { if (JSON.stringify(is) !== JSON.stringify(under)) under = is; }
  const url = new URL(location.href);
  if (is.place !== 'ticket' && url.searchParams.has('agent')) { url.searchParams.delete('agent'); history.replaceState(history.state, '', url); }
  agent = url.searchParams.get('agent') ?? '';
  of = url.searchParams.get('project') ?? '';
  if (is.place !== 'ticket' || !began) project = of; // what lies below a ticket stays as it was
  const says = sorted(url.searchParams);
  if (JSON.stringify(says) !== JSON.stringify(query)) query = says;
  if (!talks(is)) before = { ...is, of, agent };
}
/** The conversation that fills the page. */
const talks = (is) => is.place === 'agents' && ['', 'chat'].includes(is.what);
const FILTERS = new Set(), left = {}; // the names of what the filter holds, and what of it each page had when one left it
/** These names are there again when one comes back to the page: lib/filter.svelte.js. */
export const comesBack = (names) => { for (const name of names) FILTERS.add(name); };
const pageOf = ({ place, what }, project) => `${project} ${place} ${what || PLACES[place].tabs?.[0] || ''}`;
/** What a page was searched by does not follow to another one, and is there again when one comes back. It stays while something lies over that page.
 *  `says`: the address of the next one says itself what stands behind the "?". */
function turns(is, says) {
  if (PLACES[is.place].over) return;
  const url = new URL(location.href), next = pageOf(is, url.searchParams.get('project') ?? ''), before = pageOf(under, project);
  if (next === before) return;
  left[before] = Object.entries(query).filter(([name]) => FILTERS.has(name));
  if (!says && is.place !== under.place) for (const name of Object.keys(sorted(url.searchParams))) if (!COMING.includes(name)) url.searchParams.delete(name);
  if (!Object.keys(sorted(url.searchParams)).some((name) => FILTERS.has(name))) for (const [name, value] of left[next] ?? []) url.searchParams.set(name, value);
  if (url.href !== location.href) history.replaceState(history.state, '', url);
}
/** Writes what the page is searched by: sift({ q: 'coupon', epic: '' }). It is no step on the way back. */
export function sift(asked) {
  const url = new URL(location.href);
  for (const [name, value] of Object.entries(asked)) if (value) url.searchParams.set(name, value); else url.searchParams.delete(name);
  if (url.href === location.href) return;
  history.replaceState(history.state, '', url);
  query = sorted(url.searchParams);
}

/**
 * What the person has in front of them, for somebody to whom they say "that": the place, the project where it is about one, the ticket or the agent, and
 * the moment. In a conversation that fills the page it is what they came from. undefined where nobody knows. The places have the names that the daemon
 * knows (internal/runtimehttp/place.go): one agent, those who work, the terminals, the Team room.
 */
export function inFront() {
  const is = talks(now) ? before : { ...now, of, agent };
  if (!is) return undefined;
  const one = is.place === 'agents' && is.what !== 'room' ? is.part : '';
  const place = is.place !== 'agents' ? is.place : one ? 'agent' : { room: 'room', terminal: 'watch' }[is.what] ?? 'team';
  return {
    place, before: talks(now) || undefined, at: seen() ? new Date(seen()).toISOString() : undefined,
    project: OF_PROJECT.includes(place) && is.of || undefined, ticket: is.place === 'ticket' ? Number(is.what) || undefined : undefined,
    agent: one || (is.place === 'ticket' && is.agent) || undefined,
  };
}
const OF_PROJECT = ['home', 'waits', 'score', 'inbox', 'board', 'ticket', 'room', 'team', 'watch', 'library', 'map', 'document', 'rules', 'records'];

/** A tap that wants the link here, and not beside or as a file. */
export const plain = (e) => !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey && e.button === 0;

/** Goes to a place: go(to('agents', 'chat', 'tester')). replace: the way back does not lead through where one is now. */
export function go(address, { replace = false } = {}) {
  if (address === location.hash || new URL(address, location.href).href === location.href) return;
  if (replace) history.replaceState(history.state, '', address);
  else history.pushState({ entry: ++last }, '', address);
  const { hash } = new URL(address, location.href);
  turns(read(hash) ?? lead(hash), !address.startsWith('#'));
  look();
}
/** A link to this page with another project or another search behind the "?": the browser itself would load the whole page again for it. */
function follows(e) {
  if (e.defaultPrevented || !plain(e)) return;
  const a = e.target.closest?.('a[href]');
  if (!a || a.target || a.hasAttribute('download') || a.origin !== location.origin || a.pathname !== location.pathname || a.search === location.search || !a.hash.startsWith('#/')) return;
  e.preventDefault();
  go(a.pathname + a.search + a.hash);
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

const LEFT = 'ws-left';
/** The person goes to a Git server now, and comes back to the one address that it knows: here stands where they were. */
export function leaves() { try { sessionStorage.setItem(LEFT, location.hash); } catch {} }
function wasAt() {
  let was = '';
  try { was = sessionStorage.getItem(LEFT) ?? ''; sessionStorage.removeItem(LEFT); } catch {}
  return read(was)?.place === 'connectors' ? was : write('connectors');
}

/** Follows the address of the browser. Returns what ends that. */
export function followAddress() {
  const url = new URL(location.href);
  // What opened something before 0.38: the way back from a sign-in at a Git server (lib/git.js).
  const settings = url.searchParams.get('settings');
  if (settings) { url.searchParams.delete('settings'); url.hash = url.searchParams.has('git') ? wasAt() : `#/settings/${encodeURIComponent(settings)}`; history.replaceState(history.state, '', url); }
  last = Math.max(0, ...Object.keys(places).map((k) => parseInt(k, 10)).filter(Number.isFinite), history.state?.entry ?? 0);
  look();
  began = true;
  under = PLACES[now.place].over ? below(now.place) : now;
  window.addEventListener('popstate', look);
  window.addEventListener('pagehide', keepPlaces);
  document.addEventListener('click', follows);
  return () => { document.removeEventListener('click', follows); window.removeEventListener('popstate', look); window.removeEventListener('pagehide', keepPlaces); };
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
