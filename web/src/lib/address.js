// The addresses of the page (docs/adr/0034, 0064). Each place, project, ticket, agent and conversation has one that can be opened, sent and gone back to:
//
//   /app/?project=shop&at=2026-12-29T06:30:00Z#/board/pipeline/812
//
// Behind "?" stands what holds for the whole page, the project and the moment, so it stays when the place changes, and what a page is searched by. Behind
// "#/" stands the place: the page, its tab, and the one thing in it. The page is one file and nobody has to serve a path for each ticket. Nothing here needs a browser: the phone app can read the same addresses.

/**
 * bar: which name in the menu is lit. what: it names one thing. tabs: the tabs of a page, the first one is the default, and `what` is one of them.
 * parts: what there is of that thing, or 'any': the one thing in that tab. over: it lies over the place one was at, or over this one when one comes
 * from elsewhere. one: the page is about one project, so the one it shows is written into the address and can be sent.
 */
export const PLACES = {
  home: { bar: 'home', tabs: ['progress', 'quality', 'cost'] },
  waits: { bar: 'home' }, // which project waits for which other one
  score: { bar: 'home', what: 'must', over: 'home/quality' }, // one of the six scores: what it is made of
  projects: { bar: 'home' },
  new: { bar: 'home', over: 'home' }, // new work
  inbox: { bar: 'inbox', tabs: ['open', 'asked', 'done'], parts: 'any' },
  chat: { bar: 'chat', what: true }, // the conversations, or the one with this agent
  room: { bar: 'chat', what: true, one: true }, // what the agents of a project write each other, or only what names this ticket
  board: { bar: 'board', tabs: ['backlog', 'sprint', 'pipeline', 'estimate'], parts: 'any', one: true },
  ticket: { bar: 'board', what: 'must', over: 'board' },
  team: { bar: 'team', tabs: ['now', 'agents', 'scheduled', 'events', 'kagent', 'finished'], parts: 'any' },
  agent: { bar: 'team', what: 'must', parts: ['files', 'about'] }, // its terminal, the files it changed, what is known of it
  watch: { bar: 'team', what: true }, // terminals and other panes side by side, in the arrangement of this name
  library: { bar: 'library', tabs: ['artifacts', 'files', 'memory', 'relations', 'sources', 'code'], parts: 'any' },
  map: { bar: 'library', what: true, parts: 'any', one: true }, // what was asked, and what stands in the middle of the map; the second one also without the first
  document: { bar: 'library', what: 'must', over: 'map' }, // a source of the library, with the place in it
  own: { bar: 'library', what: 'must', over: 'library/memory' }, // one of the things that Agenity knows about the person who looks
  people: { bar: 'people', tabs: ['people', 'who'], parts: 'any' },
  connectors: { bar: 'connectors' },
  places: { bar: 'places', tabs: ['all', 'agents', 'rules', 'about'], parts: ['checks', 'clusters'] },
  rules: { bar: 'rules', tabs: ['who', 'roles', 'skills'], parts: 'any' }, // by what the agents work, in all projects or in the chosen one; also one role or one skill
  records: { bar: 'records', tabs: ['audit', 'storage'], parts: 'any' },
  me: { bar: 'me', tabs: ['profile', 'subscriptions', 'tell', 'appearance', 'voice', 'devices'] }, // the person's own pages
  more: { bar: 'more' }, // a phone: all that has no name in its bar
};

const plain = (text) => { try { return decodeURIComponent(text); } catch { return text; } };
const has = (place) => Object.hasOwn(PLACES, place);

/** The place that a hash names: { place, what, part }, or null when it names none. */
export function read(hash) {
  if (!hash.startsWith('#/')) return null;
  const [name = '', what = '', part = '', ...more] = hash.slice(2).split('/').map(plain);
  const place = name || 'home', is = has(place) && PLACES[place];
  if (!is || more.length || (is.what === 'must' && !what) || (what && !is.what && !is.tabs?.includes(what))) return null;
  if (part && ((is.parts !== 'any' && !is.parts?.includes(part)) || (is.tabs && !what))) return null;
  return { place, what: is.tabs?.[0] === what && !part ? '' : what, part };
}

/** The hash of a place: write('agent', 'tester', 'files') is "#/agent/tester/files". A page and its first tab have the same one. */
export function write(place, what = '', part = '') {
  const tabs = has(place) ? PLACES[place].tabs : undefined;
  const one = part ? [what || tabs?.[0] || '', part] : what && what !== tabs?.[0] ? [what] : [];
  return `#/${place === 'home' && !one.length ? '' : [place, ...one].map(encodeURIComponent).join('/')}`;
}

/** What lies below a place that is opened over others, when one came to it from elsewhere. */
export function below(place) {
  const [name, what = ''] = PLACES[place].over.split('/');
  return { place: name, what, part: '' };
}

/** What a link that lets somebody in ends with, and one that signs in one more browser of a person. */
export const LINK = { isNew: 'come-in', mine: 'sign-in' };
/** Such a link: { code, isNew }, or null. It is no place: the page asks what to do with it before it shows any. */
export function linkIn(hash) {
  const [, what, code] = hash.match(/^#(come-in|sign-in)=([\w-]+)$/) ?? [];
  return code ? { code, isNew: what === LINK.isNew } : null;
}

// Where the places stood until 0.38.1, and where the same stands now (docs/adr/0064). What one asked or opened there goes along.
const SETTINGS = {
  appearance: ['me', 'appearance'], voice: ['me', 'voice'], accounts: ['me', 'subscriptions'], phones: ['me', 'devices'],
  people: ['people'], roles: ['rules', 'roles'], clusters: ['places', 'all', 'clusters'], checks: ['places', 'all', 'checks'], costs: ['home', 'cost'],
  runtime: ['places', 'agents'], skills: ['rules', 'skills'], rules: ['places', 'rules'], about: ['places', 'about'],
};
const MOVED = {
  state: () => ['home'], talk: (one) => ['chat', one], mine: (asked) => ['library', 'memory', asked],
  library: (asked, middle) => (asked || middle) && ['map', asked, middle],
  inbox: (one) => one && ['inbox', 'open', one],
  people: (tab) => tab === 'roles' && ['rules', 'roles'], places: (tab) => tab === 'skills' && ['rules', 'skills'], // until 0.45
  settings: (section) => (Object.hasOwn(SETTINGS, section) ? SETTINGS[section] : ['more']),
};
// The names that views had until 0.38. A view that a person has made has the address of its own name.
const BEFORE = {
  '': 'home', home: 'home', chat: 'chat', project: 'home', 'team-room': 'room', talk: 'room', board: 'board', work: 'watch/agents', mesh: 'team', tasks: 'team', settings: 'more',
};

/** Where an address leads that is not one of today's: an old one, one with a mistake, or none at all. */
export function lead(hash) {
  if (hash.startsWith('#/')) {
    const [place, what = '', part = ''] = hash.slice(2).split('/').map(plain);
    const now = Object.hasOwn(MOVED, place) && MOVED[place](what, part);
    // Something is wrong in it: as far as it can be read.
    return (now && read(write(...now))) || (has(place) && (read(write(place, what)) || read(write(place)))) || { place: has(place) ? PLACES[place].bar : 'home', what: '', part: '' };
  }
  const name = plain(hash.replace(/^#/, '')).toLowerCase();
  return read(`#/${Object.hasOwn(BEFORE, name) ? BEFORE[name].replace(/^home$/, '') : write('watch', name).slice(2)}`);
}
