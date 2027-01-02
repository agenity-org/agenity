// The addresses of the page (docs/adr/0034, 0064, 0078). Each place, project, ticket, agent and conversation has one that can be opened, sent and gone back to:
//
//   /app/?project=shop&at=2026-12-29T06:30:00Z#/board/pipeline/812
//
// Behind "?" stands what holds for the whole page, the project and the moment, so it stays when the place changes, and what a page is searched by. Behind
// "#/" stands the place: the page, its tab, and the one thing in it. The page is one file and nobody has to serve a path for each ticket. Nothing here needs a browser: the phone app can read the same addresses.

/** The first places of the menu, in their order: Ctrl and a number leads there. */
export const BY_KEY = ['home', 'inbox', 'agents', 'board', 'library'];

/**
 * bar: which name in the menu is lit. what: it names one thing. tabs: the tabs of a page, the first one is the default, and `what` is one of them.
 * parts: what there is of that thing, or 'any': the one thing in that tab. over: it lies over the place one was at, or over this one when one comes
 * from elsewhere. one: the page is about one project, so the one it shows is written into the address and can be sent.
 */
export const PLACES = {
  home: { bar: 'home', tabs: ['progress', 'quality', 'cost'] },
  waits: { bar: 'home' }, // which project waits for which other one
  score: { bar: 'home', what: 'must', over: 'home/quality' }, // one of the scores: what it is made of
  projects: { bar: 'home' },
  new: { bar: 'home', over: 'home' }, // new work
  inbox: { bar: 'inbox', tabs: ['open', 'asked', 'done'], parts: 'any' },
  // Who works, one thing seen in several ways: the conversation, the terminal, what one did, made and wrote down; `part` is who it is, by name or ID.
  // room: what the agents of a project write each other, or only what names this ticket. list: all of them with what they use, and the finished ones.
  agents: { bar: 'agents', tabs: ['chat', 'terminal', 'steps', 'results', 'record', 'room', 'list'], parts: 'any' },
  watch: { bar: 'agents', what: 'must' }, // terminals and other panes side by side, in the arrangement of this name
  board: { bar: 'board', tabs: ['backlog', 'sprint', 'pipeline', 'estimate'], parts: 'any', one: true },
  ticket: { bar: 'board', what: 'must', parts: ['work', 'checked', 'safe', 'read', 'merged', 'tried', 'proven', 'rolled_out'], over: 'board' }, // also one step of its way
  library: { bar: 'library', tabs: ['artifacts', 'files', 'memory', 'relations', 'sources', 'code', 'loose'], parts: 'any' },
  map: { bar: 'library', what: true, parts: 'any', one: true }, // what was asked, and what stands in the middle of the map; the second one also without the first
  document: { bar: 'library', what: 'must', over: 'map' }, // a source of the library, with the place in it
  own: { bar: 'library', what: 'must', over: 'library/memory' }, // one of the things that Agenity knows about the person who looks
  users: { bar: 'users', tabs: ['users', 'groups', 'roles'], parts: 'any' }, // who may do what here (docs/adr/0076); also one user, group or role
  connectors: { bar: 'connectors', what: true, parts: 'any' }, // one of them, or 'job' with one, or 'add' with a kind, or 'own'
  rules: { bar: 'rules', tabs: ['who', 'roles', 'skills', 'limits', 'texts', 'keys'], parts: 'any' }, // by what the agents work, in all projects or in the chosen one; also one role, skill, text or step
  records: { bar: 'records', tabs: ['audit', 'storage'], parts: 'any' },
  me: { bar: 'me', tabs: ['profile', 'accounts', 'tell', 'appearance', 'voice', 'devices', 'about'], parts: 'any' }, // the person's own pages; also one account, or 'add' for another one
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

/** The hash of a place: write('agents', 'results', 'tester') is "#/agents/results/tester". A page and its first tab have the same one. */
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

/** What a link that lets somebody in ends with: of whom nothing is known yet, who stands in the list already, and one that signs in one more browser of a person. */
export const LINK = { isNew: 'come-in', awaited: 'welcome', mine: 'sign-in' };
/** Such a link: { code, isNew, named }, or null; named: somebody has written down already what they are called. It is no place: the page asks what to do with it before it shows any. */
export function linkIn(hash) {
  const [, what, code] = hash.match(/^#(come-in|welcome|sign-in)=([\w-]+)$/) ?? [];
  return code ? { code, isNew: what !== LINK.mine, named: what !== LINK.isNew } : null;
}

// Where the places stood until 0.38.1, and where the same stands now (docs/adr/0064). What one asked or opened there goes along.
const SETTINGS = {
  appearance: ['me', 'appearance'], voice: ['me', 'voice'], accounts: ['me', 'accounts'], phones: ['me', 'devices'],
  people: ['users'], roles: ['rules', 'roles'], clusters: ['connectors', 'job', 'checks'], checks: ['connectors', 'job', 'checks'], costs: ['home', 'cost'],
  runtime: ['rules', 'limits'], skills: ['rules', 'skills'], rules: ['rules', 'texts', 'project'], about: ['me', 'about'],
};
// Chat and Team were two pages until 0.40, and an agent, its team's room and the terminals side by side had pages of their own (docs/adr/0078).
// Any other word there named the agents of others.
const TEAM = { scheduled: 'scheduled', events: 'events', finished: 'finished' };
const team = (tab, id) => (id ? ['agents', 'steps', id] : tab === 'agents' ? ['agents', 'list'] : !tab || tab === 'now' ? ['agents', 'terminal'] : ['agents', 'list', '', { state: Object.hasOwn(TEAM, tab) ? TEAM[tab] : 'elsewhere' }]);
// Places was a page beside Connectors before docs/adr/0095. Each of its lines is a job there.
const PARTS = { git: 'code', agents: 'place', checks: 'checks', clusters: 'checks', tests: 'tests', release: 'release', models: 'models', voice: 'voice' };
const MOVED = {
  chat: (one) => ['agents', one && 'chat', one], room: (ticket) => ['agents', 'room', ticket], team, watch: () => ['agents', 'terminal'],
  agent: (name, of) => (name ? ['agents', { files: 'results', about: 'record' }[of] ?? 'terminal', name] : ['agents']),
  state: () => ['home'], talk: (one) => ['agents', one && 'chat', one], mine: (asked) => ['library', 'memory', asked],
  library: (asked, middle) => (asked || middle) && ['map', asked, middle],
  inbox: (one) => one && ['inbox', 'open', one],
  people: (tab) => (tab === 'roles' ? ['rules', 'roles'] : ['users']),
  places: (tab, part) => ({ skills: ['rules', 'skills'], rules: ['rules', 'texts', 'project'], agents: ['rules', 'limits'], about: ['me', 'about'] })[tab] // until 0.45 and 0.51
    ?? (Object.hasOwn(PARTS, part) ? ['connectors', 'job', PARTS[part]] : ['connectors']),
  me: (tab) => tab === 'subscriptions' && ['me', 'accounts'], // while the page held the subscriptions alone
  settings: (section) => (Object.hasOwn(SETTINGS, section) ? SETTINGS[section] : ['more']),
};
// The names that views had until 0.38. A view that a person has made has the address of its own name.
const BEFORE = {
  '': 'home', home: 'home', chat: 'agents', project: 'home', 'team-room': 'agents/room', talk: 'agents/room', board: 'board', work: 'watch/agents', mesh: 'agents/terminal', tasks: 'agents/terminal', settings: 'more',
};

/** Where an address leads that is not one of today's: an old one, one with a mistake, or none at all. `asks`: what the page is searched by there. */
export function lead(hash) {
  if (hash.startsWith('#/')) {
    const [place, what = '', part = ''] = hash.slice(2).split('/').map(plain);
    const now = Object.hasOwn(MOVED, place) && MOVED[place](what, part);
    // Something is wrong in it: as far as it can be read.
    const there = now && read(write(...now.slice(0, 3)));
    return (there && { ...there, ...(now[3] && { asks: now[3] }) }) || (has(place) && (read(write(place, what)) || read(write(place)))) || { place: has(place) ? PLACES[place].bar : 'home', what: '', part: '' };
  }
  const name = plain(hash.replace(/^#/, '')).toLowerCase();
  return read(`#/${Object.hasOwn(BEFORE, name) ? BEFORE[name].replace(/^home$/, '') : write('watch', name).slice(2)}`);
}
