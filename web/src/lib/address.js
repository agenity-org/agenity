// The addresses of the page (docs/adr/0034). Each place, project, ticket, agent and conversation has one that can be opened, sent and gone back to:
//
//   /app/?project=shop&at=2026-12-29T06:30:00Z#/agent/tester/changes
//
// Behind "?" stands what holds for the whole page, the project and the moment, so it stays when the place changes. Behind "#/" stands the place, for the
// page is one file and nobody has to serve a path for each ticket. Nothing here needs a browser: the phone app can read the same addresses.

/** bar: which name in the bar is lit. what: it names one thing. parts: what there is of that thing. over: it lies over the place one was at. */
export const PLACES = {
  home: { bar: 'home' },
  state: { bar: 'state' },
  score: { bar: 'state', what: 'must', over: 'state' }, // one of the six scores: what it is made of
  talk: { bar: 'talk', what: true }, // the conversations, or the one with this agent
  room: { bar: 'talk', what: true }, // what the agents of a project write each other, or only what names this ticket
  board: { bar: 'board' },
  ticket: { bar: 'board', what: 'must', over: 'board' },
  team: { bar: 'team' },
  agent: { bar: 'team', what: 'must', parts: ['files', 'about'] }, // its terminal, the files it changed, what is known of it
  watch: { bar: 'team', what: true }, // terminals and other panes side by side, in the arrangement of this name
  library: { bar: 'library', what: true, parts: 'any' }, // what was asked, and what stands in the middle of the map; the second one also without the first
  document: { bar: 'library', what: 'must', over: 'library' }, // a source of the library, with the place in it
  mine: { bar: 'library', what: true }, // what Agenity knows about the person who looks, and what they looked for in it
  own: { bar: 'library', what: 'must', over: 'mine' }, // one of these things
  projects: { bar: 'projects' },
  waits: { bar: 'home' }, // which project waits for which other one
  more: { bar: 'more' },
  settings: { bar: 'more', what: 'must' },
  new: { bar: 'home', over: 'home' }, // new work
};

const plain = (text) => { try { return decodeURIComponent(text); } catch { return text; } };

/** The place that a hash names: { place, what, part }, or null when it names none. */
export function read(hash) {
  if (!hash.startsWith('#/')) return null;
  const [name = '', what = '', part = '', ...more] = hash.slice(2).split('/').map(plain);
  const place = name || 'home', is = Object.hasOwn(PLACES, place) && PLACES[place];
  if (!is || more.length || (is.what === 'must' && !what) || (what && !is.what) || (part && is.parts !== 'any' && !is.parts?.includes(part))) return null;
  return { place, what, part };
}

/** The hash of a place: write('agent', 'tester', 'files') is "#/agent/tester/files". */
export const write = (place, what = '', part = '') => `#/${place === 'home' ? '' : [place, ...(part ? [what, part] : what ? [what] : [])].map(encodeURIComponent).join('/')}`;

/** What a link that lets somebody in ends with, and one that signs in one more browser of a person. */
export const LINK = { isNew: 'come-in', mine: 'sign-in' };
/** Such a link: { code, isNew }, or null. It is no place: the page asks what to do with it before it shows any. */
export function linkIn(hash) {
  const [, what, code] = hash.match(/^#(come-in|sign-in)=([\w-]+)$/) ?? [];
  return code ? { code, isNew: what === LINK.isNew } : null;
}

// The names that views had until 0.38, and where the same stands now. A view that a person has made has the address of its own name.
const BEFORE = {
  '': 'home', home: 'home', chat: 'talk', project: 'state', 'team-room': 'room', talk: 'room', board: 'board', work: 'watch/agents', mesh: 'team', tasks: 'team', settings: 'more',
};

/** Where an address leads that is not one of today's: an old one, one with a mistake, or none at all. */
export function lead(hash) {
  if (hash.startsWith('#/')) { // something is wrong in it: as far as it can be read
    const [place, what] = hash.slice(2).split('/').map(plain);
    return read(write(place, what)) || read(write(place)) || { place: PLACES[place]?.bar || 'home', what: '', part: '' };
  }
  const name = plain(hash.replace(/^#/, '')).toLowerCase();
  return read(`#/${Object.hasOwn(BEFORE, name) ? BEFORE[name].replace(/^home$/, '') : write('watch', name).slice(2)}`);
}
