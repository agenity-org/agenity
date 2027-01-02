// What Agenity has in the Library of the tests: what agents made, the files, the lessons, and where all of it comes from. Who answers is the
// stand-in with which the page is tested too (web/tests/stand-in/artifacts.ts, web/tests/sources-stand-in.ts), so a phone reads what the page reads.
import type { ServerResponse } from 'node:http';
import { sources, sourcesSay, type Connection, type Place } from '../../../web/tests/sources-stand-in';
import { artifacts, artifactsSays, MADE, made, version } from '../../../web/tests/stand-in/artifacts';
import type { State } from './agenity';
import { memoryOf, THEN } from './projects';

export { made, version };
export type Shelves = { made: ReturnType<typeof artifacts>; sources: ReturnType<typeof sources>; stores: object[] };
const before = (hours: number) => new Date(+THEN - hours * 3_600_000).toISOString();

export const LESSONS = () => [
  { id: 'l1', title: 'The till needs a moment', text: 'The test of the till waits for `till.ready`, and not for a time.', state: 'draft', by: 'ada', when: before(5), ticket: 2, rests_on: ['shop/pay.js'], strange: true, moved: ['shop/pay.js'] },
  { id: 'l2', title: 'Prices have no cents', text: 'They are rounded where they are written, never where they are counted.', state: 'confirmed', by: 'kim', when: before(30), given: 3, helped: 2 },
  { id: 'l3', title: 'The list of the publishers is read at night', text: 'It is so since the spring.', state: 'leaves', by: 'kim', when: before(200), doubt: [{ why: 'It is read when somebody opens it.' }] },
];
const MORE = [
  { id: 'file:docs/hours.md', title: 'Opening hours', kind: 'text', when: before(40), there: true },
  { id: 'file:docs/flour.md', title: 'Where the flour comes from', kind: 'text', when: before(60), there: true },
  { id: 'file:scans/menu-1987.pdf', title: 'scans/menu-1987.pdf', kind: 'unread', when: before(900), there: true },
];
export const folder = (more: Partial<Place> = {}): Place => ({ id: 'p1', title: 'Suppliers', url: 'https://files.example.com/own/f1', files: 41, unread: 3, ...more });
export const account = (more: Partial<Connection> = {}): Connection => ({ id: 'k1', kind: 'cabinet', at: 'Cabinet', account: 'ann@bakery.example', read: before(0.2), places: [folder()], ...more });

/** An Agenity of today: all of it is there, and a phone may read it. */
export function shelves(state: State, made = MADE()): Shelves {
  const has = artifacts(), is = sources(), known = (state.memory = memoryOf());
  has.has = made.map((a) => ({ ...a, team: 'bookshop', used: a.used.map((u: object) => ('team' in u ? { ...u, team: 'bookshop' } : u)) }));
  has.files.bookshop = [...known.library.newest, ...MORE];
  has.lessons.bookshop = LESSONS();
  is.connections = [account({ beside: [folder({ id: 'p2', title: 'Awnings', project: 'https://git.example/ann/kiosk', files: 2, unread: 0 })] })];
  return (state.library = { made: has, sources: is, stores: [{ name: 'Neo4j', for: 'relations', state: 'connected' }, { name: 'PostgreSQL with pgvector', for: 'meaning', state: 'filling', waits: 1240 }] });
}

/** What it answers, where it is asked for one of these. true: it has answered by itself. A phone only reads them. */
export function shelvesSay(state: State, method: string, path: string, query: URLSearchParams, res: ServerResponse): [unknown, number?] | true | undefined {
  const is = state.library, at = path.slice('/api/v1'.length), [, team, part] = at.match(/^\/teams\/([^/]+)\/memory(?:\/(\w+))?$/) ?? [];
  if (!is || method !== 'GET' || !team && !/^\/(artifacts|sources)(\/|$)/.test(at)) return undefined;
  if (at === '/sources') return sourcesSay(is.sources, method, '', query, null);
  if (part === 'stores') return [{ stores: is.stores }];
  return artifactsSays({ of: { artifacts: is.made }, library: { bookshop: state.memory } }, { method, path: at, query, body: null, req: null as never, res });
}
