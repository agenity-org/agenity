// Where the person is in the app, for Agenity, to whom they say "that", "here" or "him" (docs/adr/0019). The names of the places are
// the page's (web/src/lib/address.js), and the daemon says what they are called. A conversation fills the screen of a phone, so
// what counts in one is what they came from. A ticket and the chat with an agent lie over the bar: whoever wants to speak about one
// has to close it first, so for a minute, and until they go elsewhere, it is still that.
import { usual } from '../../../web/src/lib/artifacts.js';
import { seen } from './moment';

/** place: a name of the page. before: they stand in the conversation, and came to it from there. at: the moment that the app showed, if that is over. */
export type Where = { place: string; project?: string; ticket?: number; agent?: string; before?: boolean; at?: string };
export type Asked = { name?: string; team?: string; number?: string; whose?: string; part?: string };

const PLACES: Record<string, string> = {
  '': 'home', home: 'home', inbox: 'inbox', agents: 'agents', agent: 'agents', state: 'state', board: 'board', ticket: 'ticket', project: 'team', room: 'room',
  library: 'library', artifact: 'library', source: 'document', own: 'own', sentence: 'mine', settings: 'settings',
};
const TALKS = ['chat', 'live'], JUST = 60_000;
const chatWith = (agent: string): Where => ({ place: 'agent', agent });

let now: Where | null = null; // the place where they are, or were before the conversation
let over: { is: Where; until: number } | null = null; // what lay over it and was just closed
let from: Where | null = null, talks = false; // from what they came to the conversation
let read = ''; // the agent whose chat they have read since the last place

/**
 * They are at this path of the app. shown: the project that the places show, '' for all of them. itself: the name of Agenity, whose chat is no place.
 * More, the filter and the page that connects a phone are only the way to another place, and change nothing.
 */
export function isAt(path: string, asked: Asked, shown: string, itself = '') {
  const [, first = ''] = path.split('/'), talk = TALKS.includes(first);
  if (talk && !talks) from = over && Date.now() < over.until ? over.is : now;
  talks = talk;
  if (first === 'chat' && asked.name && asked.name !== itself) read = asked.name;
  const own = first === 'library' && (asked.whose || usual(asked.part)) === 'mine', place = own && asked.part === 'memory' ? 'mine' : PLACES[first];
  if (!place) return;
  const project = ['ticket', 'source'].includes(first) ? asked.team : ['project', 'room'].includes(first) ? asked.name : ['mine', 'own', 'settings'].includes(place) ? '' : shown;
  const is: Where = { place, project: project || undefined, ticket: place === 'ticket' ? Number(asked.number) || undefined : undefined };
  if (!read && JSON.stringify(is) === JSON.stringify(now)) return;
  const closed = read ? chatWith(read) : now?.place === 'ticket' && place !== 'ticket' ? now : null;
  over = closed && { is: closed, until: Date.now() + JUST };
  read = ''; now = is;
}

/** What goes along with what they say to this one. undefined where nobody knows it: they opened the app in the conversation. */
export function inFront(to: string): Where | undefined {
  const just = over && Date.now() < over.until && over.is.agent !== to ? over.is : now; // in the field of a place: what they have just closed
  const is = !talks ? just : read && read !== to ? chatWith(read) : from?.agent === to ? now : from;
  if (!is) return undefined;
  const at = seen();
  return { ...is, before: talks || undefined, at: at ? new Date(at).toISOString() : undefined };
}
