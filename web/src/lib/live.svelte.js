// What the daemon says about the agents and their projects, kept up to date for the whole page, and whether the person is
// signed in. A view reads `live`; nobody else asks for the same again.
import './calls.js';
import { newsOfArtifacts } from './artifacts.svelte.js';
import { registerRoster } from './agentIdentity.js';
import { chats, forgetChats, loadChats, watchChats } from './chats.svelte.js';
import { courseNews } from './courses.svelte.js';
import { newsForAll } from './followed.svelte.js';
import { ticketNews } from './home.svelte.js';
import { forgetKept } from './kept.svelte.js';
import { LASTS, askBy, failed, line, onBack } from './line.svelte.js';
import { setItself } from './itself.svelte.js';
import { clearLink, forgetPeople, linkHere, loadPeople, people, tellsApart } from './people.svelte.js';
import { flash } from './says.svelte.js';
import { cameBack, takesSession, tellsBack } from './service.js';
import { setupChanged } from './setup.js';
import { theseAreHere } from './work.svelte.js';
import { doubted, goesOnNow, goOut, renamedTo, throwAllAway } from './written.svelte.js';
import { byAge, newNames } from '../components/ws/layoutWs.js';
import { w } from '../words/index.js';

const API = '/api/v1';
const { signInAgain: SIGN_IN_AGAIN, noAccess: NO_ACCESS } = w.works.page;

let sessions = $state.raw([]), teams = $state.raw([]), memberships = $state.raw([]), events = $state.raw([]);
let rights = $state.raw(null), elsewhere = $state.raw([]); // see lib/rights.svelte.js
let memoryLow = $state(''); // what the daemon says while the memory is nearly used up
let asksThere = $state.raw([]); // the accounts with agents that do nothing before somebody has signed in to them in the cluster
let version = $state('');
// Whether the daemon takes a token. It says so itself on /healthz, null until then.
// A 401 would not tell: a sign-in gate in front of a daemon without one sends it too.
let takesToken = $state(null);
let waits = $state(''); // why the page has not begun yet
let needLogin = $state(false), loginError = $state('');
let comesIn = $state.raw(null); // the link that lets somebody in, with which the page was opened
let tried = $state(false); // somebody has tried a sign-in service in this tab
let closed = $state.raw(null); // { why, out }: the daemon itself does not let this person in
let refused = $state(''); // what to do when a gate in front refuses, in the middle
let gate = $state(''); // whom a gate in front lets in, as oauth2-proxy says it with each answer (GAP-Auth); '' where there is none
let left = $state(false); // the person has signed out at that gate
let rebuilds = $state(0); // how often it let in again: what it had cut off begins anew
// Two questions in a row without a good answer, and not only for a moment: then what the page shows is no longer known. Whether nobody is there says
// line.svelte.js. This is for who answers with something else, as a gate with a page. One that refuses did answer.
let misses = 0, missed = 0, lost = $state(false), since = $state(0);
let answered = 0; // when the last answer came; a question from before says nothing any more
// There are no agents: at once when the first answer says so, and later only when it lasts.
// One that is started again can be off the list for some seconds.
let none = $state(false);
let noneSince = null;

const silent = $derived((line.cut || lost) && !refused);
const shown = $derived(silent ? sessions.map((s) => ({ ...s, unknown: true })) : sessions);

export const live = {
  /** The agents as they were told last, and the same marked unknown while the daemon does not answer. */
  get sessions() { return sessions; }, get shown() { return shown; },
  get teams() { return teams; }, get memberships() { return memberships; }, get events() { return events; },
  get rights() { return rights; }, get elsewhere() { return elsewhere; },
  get memoryLow() { return memoryLow; }, get asksThere() { return asksThere; }, get version() { return version; },
  get takesToken() { return takesToken; }, get waits() { return waits; }, get needLogin() { return needLogin; }, get loginError() { return loginError; },
  get comesIn() { return comesIn; }, get tried() { return tried; }, get closed() { return closed; }, get gate() { return gate; }, get left() { return left; },
  get refused() { return refused; }, get rebuilds() { return rebuilds; }, get silent() { return silent; },
  /** While it does not answer: when it answered last. */
  get since() { return line.cut ? line.at : since; },
  /** Nobody is there, and it is not only for a moment. */
  // The conversations know of the first agent at once, this list up to 2.5 s later. In between nobody loses what they have begun to fill in.
  get none() { return none && !chats()?.some((c) => !c.itself); },
  /** The first answer is there. */
  get known() { return noneKnown; },
};
let noneKnown = $state(false);

/** Who is there and can work, as one text. */
const canWork = (all) => all.map((s) => [s.name, !!s.exited, !!s.paused, s.coming_back?.state, s.halt?.kind, s.rests, s.rest?.until].join()).sort().join('|');

const heard = new Set();
/** Calls it after each answer: ({ renamed, itself }), renamed is a Map of the old names to the new. Returns what ends that. */
export function onAgents(call) { heard.add(call); return () => heard.delete(call); }

function getToken() { try { return localStorage.getItem('chepherd-token') || ''; } catch { return ''; } }
function keepToken(t) { try { if (t) localStorage.setItem('chepherd-token', t); else localStorage.removeItem('chepherd-token'); } catch {} }
export const signedIn = () => takesToken === false || !!getToken();

export async function refresh() {
  const tok = getToken();
  const began = Date.now();
  const stop = new AbortController();
  const timer = setTimeout(() => stop.abort(), 15000);
  try {
    // The daemon itself sends nobody on here. A gate does it to renew the sign-in, and then
    // the answer comes in the end, or to its sign-in page, and that is a refusal.
    const read = async (path) => {
      const r = await fetch(API + path, { redirect: 'manual', signal: stop.signal });
      if (r.type === 'opaqueredirect') return fetch(API + path).then((on) => (on.ok ? on.json() : Promise.reject())).catch(() => Promise.reject({ status: 401 }));
      if (r.status === 401 || r.status === 403 || r.status >= 502) return Promise.reject(r); // 502 and up: a gate in front of nothing
      gate = r.headers.get('gap-auth') ?? '';
      return r.json();
    };
    const [s, t, m, ev] = await Promise.all([read('/sessions'), read('/teams'), read('/memberships'), read('/events?limit=80')]);
    if (misses > 1 && !evStream) startEventStream(); // it had given up
    misses = 0; lost = false; answered = Date.now();
    if (refused || closed) { // The gate lets in again. What it had cut off has given up, so it begins anew.
      loadPeople().catch(() => {}); // it can be somebody else
      refused = ''; closed = null;
      rebuilds += 1;
      startEventStream();
    }
    // A successful poll means the daemon + token are healthy again, so let a
    // previously-capped SSE reconnect (transient-outage self-heal). The
    // backoff + the needLogin/token guard in startEventStream prevent this
    // from reintroducing a tight reconnect loop.
    evRetries = 0;
    const renamed = newNames(sessions, s.sessions);
    if (sessions.length && canWork(sessions) !== canWork(s.sessions || [])) { courseNews(); ticketNews(); } // State says which tickets nobody works on, and Home who rests
    const first = noneSince === null;
    setItself(s.itself);
    registerRoster([...(s.sessions || [])].sort(byAge).map((x) => x.name));
    sessions = s.sessions || [];
    memoryLow = s.memory_is_low || '';
    asksThere = (s.sign_ins_there || []).filter((a) => a.waits?.length);
    if (sessions.length) noneSince = 0;
    else if (!noneSince) noneSince = first ? 1 : Date.now();
    none = noneSince > 0 && Date.now() - noneSince > 15000;
    noneKnown = true;
    teams = t.teams || [];
    rights = t.rights ?? null;
    elsewhere = t.elsewhere ?? [];
    memberships = m.memberships || [];
    events = ev.events || [];
    theseAreHere(sessions);
    renamedTo(renamed);
    for (const call of heard) call({ renamed, itself: s.itself });
    goOut();
  } catch (e) {
    // Only this poll decides that somebody has to sign in: the daemon also answers 401 for
    // a refused git token. And a 401 for a token that is replaced by now says nothing.
    if (![401, 403].includes(e?.status)) { failed(began); if (began > answered) { misses += 1; if (misses === 1) missed = Date.now(); lost = misses > 1 && Date.now() - missed >= LASTS; since = answered; } return; }
    misses = 0; lost = false;
    if (tok !== getToken()) return;
    if (takesToken && e.status === 401) { stopLiveLoop(); forgets(); needLogin = true; return; }
    const no = e.status === 403 ? await e.json?.().catch(() => null) : null;
    stopEventStream();
    if (no?.closed) { // it says why, and nothing of before stays on the page
      closed = { why: no.error, out: !!no.out };
      forgets(); sessions = []; teams = []; memberships = [];
      return;
    }
    refused = e.status === 401 ? SIGN_IN_AGAIN : NO_ACCESS;
    doubted();
  } finally { clearTimeout(timer); }
}

/** The next one who signs in here can be somebody else. What this one wrote and did not send waits for them in the browser. */
function forgets() { forgetPeople(); forgetChats(); forgetKept(); events = []; rights = null; elsewhere = []; }

let evStream = null;
let evRetries = 0;
let evRetryTimer = null; // queued bounded-retry setTimeout id (so we can cancel it)
let connects = () => {};
/** Agenity leads the person to somebody else, whom they asked for: (the event). */
export function onConnect(call) { connects = call; }
function startEventStream() {
  // No-op while signed out: a queued retry must NOT revive the stream after
  // sign-out/unmount (its `if (evStream) return` guard is null then, so it
  // would re-open and reflood). needLogin / no-token short-circuits that.
  if (needLogin || refused || closed || !signedIn()) return;
  if (evStream) return;
  const tok = getToken();
  const q = tok ? '?token=' + encodeURIComponent(tok) : '';
  try {
    evStream = new EventSource(`${API}/events/stream${q}`);
    evStream.onopen = () => { evRetries = 0; loadChats(); courseNews(); }; // what came while it was not there
    evStream.addEventListener('chats', loadChats);
    evStream.addEventListener('connect', (e) => connects(e));
    evStream.addEventListener('course', () => { courseNews(); ticketNews(); newsForAll(); });
    evStream.addEventListener('artifacts', newsOfArtifacts);
    evStream.onmessage = (e) => { // each stream begins with the last events again
      try { const ev = JSON.parse(e.data); if (!events.some((x) => x.id === ev.id)) events = [...events, ev].slice(-200); } catch {}
    };
    // BOUNDED backoff: the 2.5s poll already refreshes events, so a
    // misbehaving/expired-token SSE endpoint must NOT infinite-reconnect —
    // that floods the console + hammers the daemon. Cap at 4 tries, then
    // fall back to polling only. The retry timer id is stored so
    // stopLiveLoop() can clearTimeout it (else a queued retry fires after
    // sign-out and re-opens the stream, reviving the flood the cap kills).
    evStream.onerror = () => {
      refresh(); // whether the line is cut
      evStream?.close(); evStream = null;
      if (evRetries < 4) { evRetries += 1; evRetryTimer = setTimeout(startEventStream, Math.min(30000, 3000 * evRetries)); }
    };
  } catch {}
}

// Called from BOTH the start of a page that is signed in AND doLogin success, so a first-run
// token login starts the polling without a hard reload. Idempotent.
let pollIv = null;
let endChats = () => {};
let endPeople = null;
let endLine = () => {};
/** The line is back: everything is asked for anew, and what had given up begins again. */
function comesBack() {
  stopEventStream();
  evRetries = 0;
  startEventStream(); // when it opens, the chats and the courses are read
  goesOnNow();
  for (const news of [refresh, loadChats, courseNews, ticketNews, newsForAll, setupChanged]) news();
}
const looks = () => { if (line.away && document.visibilityState === 'visible') refresh(); }; // the network of this device is there again, or the person is
function startLiveLoop() {
  if (pollIv) return;
  const ends = [askBy(refresh), onBack(comesBack)];
  window.addEventListener('online', looks);
  document.addEventListener('visibilitychange', looks);
  endLine = () => { for (const end of ends) end(); window.removeEventListener('online', looks); document.removeEventListener('visibilitychange', looks); };
  refresh();
  startEventStream();
  endChats = watchChats();
  loadPeople().catch(() => {}); // the settings say why
  endPeople = setInterval(() => { if (tellsApart()) loadPeople().catch(() => {}); }, 60_000); // somebody comes, or a browser of mine
  pollIv = setInterval(refresh, 2500);
}
function stopLiveLoop() {
  if (pollIv) { clearInterval(pollIv); pollIv = null; }
  endChats(); endLine();
  clearInterval(endPeople);
  stopEventStream();
}
function stopEventStream() {
  if (evRetryTimer) { clearTimeout(evRetryTimer); evRetryTimer = null; } // kill any queued SSE retry
  try { evStream?.close(); } catch {}
  evStream = null;
}

// Reads what comes in time. The address of the page can hold the token, so no call sends it along.
async function readWithin(limit, path, headers) {
  const stop = new AbortController();
  const timer = setTimeout(() => stop.abort(), limit);
  try {
    const r = await fetch(path, { headers, signal: stop.signal, referrerPolicy: 'no-referrer' });
    if (!r.ok) throw r;
    return await r.json();
  } finally { clearTimeout(timer); }
}
// Asks the daemon how it checks who asks. It fails also when something in front answers in
// its place: a gate with 401, the others without a profile.
async function askAuth(limit) {
  const h = await readWithin(limit, '/healthz');
  const { auth } = h.profile;
  version = (h.version || '').replace(/^(?=\d)/, 'v');
  return auth;
}
// With "none" it asks nobody, and with "oidc" the gate in front brings what it asks for.
const takes = (auth) => auth !== 'none' && auth !== 'oidc';
// Keeps a token when the daemon takes it. Otherwise it returns what is wrong.
async function keepIfTaken(limit, t) {
  let headers;
  try { headers = new Headers({ Authorization: 'Bearer ' + t }); } catch { return w.frame.tokenWrong; } // no header can hold it
  try { await readWithin(limit, `${API}/sessions`, headers); } catch (e) {
    if (e?.status === 401) return w.frame.tokenWrong;
    throw e;
  }
  keepToken(t);
  return getToken() === t ? '' : w.works.page.keepsNothing;
}

/** Signs in with the token that the person pasted. true when it worked. */
export async function signIn(t) {
  if (!t) { loginError = w.frame.tokenFirst; return false; }
  try {
    takesToken = takes(await askAuth(30_000)); // it can run in another mode by now
    loginError = takesToken ? await keepIfTaken(30_000, t) : '';
  } catch (e) { loginError = e?.status === 401 ? SIGN_IN_AGAIN : w.works.page.silent; return false; }
  if (loginError || !takesToken) keepToken('');
  if (loginError) return false;
  needLogin = false;
  startLiveLoop();
  return true;
}
/** Who came in with a link or by a sign-in service has a session, which ends when they sign out. */
export const hasSession = () => people().how === 'link' && !people().token;
/** They need another link to come back. Whoever signs in with the service needs none. */
export const needsNewLink = () => hasSession() && !people().me?.there;
/** Signs out. Where a gate lets people in, its session ends: that of the place where they signed in does not, and the page says so. Returns why it did not work. */
export async function signOut() {
  if (gate) {
    stopLiveLoop(); // an answer that is under way could bring the session back
    // Where it leads to is a page behind the gate, which would sign in again without a question. So nobody follows it.
    const r = await fetch('/oauth2/sign_out', { redirect: 'manual' }).catch(() => null);
    if (r?.type !== 'opaqueredirect') { startLiveLoop(); return w.people.stillIn; }
    left = true;
  }
  if (hasSession()) fetch(`${API}/people/sign-out`, { method: 'POST' }).catch(() => {}); // it still goes out with the token
  keepToken('');
  stopLiveLoop();
  throwAllAway();
  forgets();
  needLogin = !left;
  return '';
}
/** Somebody has used the link: the page begins anew, as theirs. Otherwise it returns what is wrong. */
export function cameIn(token) {
  keepToken(token);
  if (getToken() !== token) return w.works.page.keepsNothing;
  clearLink();
  location.reload();
  return '';
}
/** What a sign-in service has sent the browser back with, by the word of the daemon. Returns what is wrong, '' when nothing is. */
async function comesFromService(word) {
  const { back } = w.signin;
  if (word === 'tried') { tried = true; tellsBack(); return ''; }
  if (word !== 'came' && word !== 'joined') return back[word] ?? back.failed;
  let token;
  try { token = await takesSession(); } catch (why) { return why.message; }
  keepToken(token);
  return getToken() === token ? '' : w.works.page.keepsNothing;
}
/** The link is not used. */
export function stays() { clearLink(); location.reload(); }
const onHash = () => { if (linkHere()) location.reload(); }; // a link that is opened where the page is already

/** Begins: asks the daemon how it checks who asks, as long as it takes, and then for everything. `begins` is called once,
 *  when that is known and before the first question about an agent. Returns what ends it. */
export function startLive(begins) {
  let left = false;
  let again;
  let limit = 5000;
  async function ask() {
    let asks;
    let wrong = '';
    try {
      asks = takes(await askAuth(limit));
      const t = new URL(location.href).searchParams.get('token');
      if (asks && t) wrong = await keepIfTaken(limit, t);
    } catch (e) {
      if (left) return;
      waits = e?.status === 401 ? SIGN_IN_AGAIN : w.works.page.keepsAsking;
      limit = Math.min(20_000, limit * 2); // a busy one needs longer
      again = setTimeout(ask, 2500);
      return;
    }
    const word = cameBack();
    if (asks && word) wrong = await comesFromService(word);
    if (left) return;
    // Where none is taken none is kept, also not an old one: what is stored goes into the
    // addresses of the streams and terminals.
    if (!asks) keepToken('');
    const url = new URL(location.href);
    if (url.searchParams.has('token')) { url.searchParams.delete('token'); history.replaceState(history.state, '', url.toString()); }
    takesToken = asks;
    if (!asks) clearLink(); // nobody has to come in here
    begins();
    window.addEventListener('hashchange', onHash);
    comesIn = linkHere();
    if (comesIn || tried) return;
    if (!signedIn()) { needLogin = true; loginError = wrong; return; }
    startLiveLoop();
    if (wrong && word) flash(wrong);
  }
  ask();
  return () => { left = true; clearTimeout(again); window.removeEventListener('hashchange', onHash); stopLiveLoop(); };
}
