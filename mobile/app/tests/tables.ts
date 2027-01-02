// The board of a project (GET /api/v1/teams/{name}/board) and the sheets of its tickets, for the tests of the Board: made by the same
// builder as those of the page (web/tests/tickets.ts), so that both show the same. Bookshop takes orders for bread besides books.
import { sheetOf, tableOf, ticket } from '../../../web/tests/tickets';
import type { State } from './agenity';
import { NOW } from './numbers';
import { openOf } from './projects';

const REPO = 'https://git.example/ada/bookshop', DAY = 24 * 3_600_000;
const at = (days: number, hour: number, minute = 0) => new Date(Math.floor(NOW / DAY) * DAY + days * DAY + (hour - 4) * 3_600_000 + minute * 60_000).toISOString();
export const STEPS = ['wishes', 'ready', 'work', 'checked', 'safe', 'read', 'merged', 'tried', 'proven', 'rolled_out'];
const by = (agent: string, model = '') => ({ agent, model }), EPICS = [{ number: 30, name: 'Orders with a time', text: 'A guest orders and comes when it is ready.', url: `${REPO}/issues/30` }, { number: 31, name: 'The shop is found' }];
const round = { id: 'r1', state: 'red', branch: 'feat/times', commit: 'abcdef0123', agent: 'kim', tickets: [9], step: 'tests', asked: at(0, 9, 10), first_error: 'the time of a closed day was offered' };

/** What the board holds: a ticket in each place, one of them for the person, two without points, and a sprint. */
export const cards = () => [
  ticket(12, 'Guests see which bread is sold out', 'wishes', { named: false, guessed: true, points: 5, epic: 31 }),
  ticket(13, 'The opening hours on the map', 'wishes', { named: false, guessed: true, points: 1, type: 'document' }),
  ticket(11, 'Pay with a card', 'ready', { points: 8, epic: 30, labels: [{ name: 'money' }], assignees: ['ada'] }),
  ticket(10, 'Which mail service costs least', 'ready', { type: 'spike', points: 2, dealt: true }),
  ticket(9, 'Choose a time to collect', 'work', { points: 5, agent: 'kim', epic: 30, sprint: true, now: { safe: 'passed' }, passed: ['checks_failed', 'safe'] }),
  ticket(8, 'The list of orders loads twice', 'work', { type: 'bug', points: 3, handed: true, agent: 'ada', sprint: true, passed: ['checked', 'safe', 'tried'] }),
  ticket(7, 'Order bread and choose a time', 'built', { points: 8, asked: 'person', back: 1, epic: 30, sprint: true, updated: at(0, 9, 40), passed: ['checked', 'safe', 'read', 'merged', 'tried'] }),
  ticket(5, 'A mail when the bread is ready', 'proven', { points: 3, epic: 30, sprint: true, updated: at(-1, 9), passed: ['checked', 'unseen', 'merged', 'proven'], now: { rolled_out: 'waits' } }),
  ticket(2, 'The page of the bakery', 'proven', { points: 5, updated: at(0, 7), epic: 31, labels: [{ name: 'money' }] }),
];
const none = { kept: 0, promise: 0, added_points: 0, back_points: 0, new: 0, keep: 0, repair: 0, learn: 0, proven: 0, net: 0, hours: 4, over: true };
const PAST = [
  { ...none, from: at(-1, 8), until: at(-1, 12), new: 3, keep: 2, repair: 1, proven: 6, net: 6 },
  { ...none, from: at(-1, 12), until: at(-1, 16), goal: 5, promised: [3, 5], promise: 6, kept: 3, added: [7], added_points: 3, back: [1], back_points: 3, new: 3, learn: 3, proven: 6, net: 3, held: 'ready', held_for: 9000, change: 9, reviewed: true },
];
export const ENDED = Date.parse(PAST[1].from);
const seven = {
  text: 'A guest chooses a bread, says how many, and **chooses a time** to collect it.', proven_when: 'A guest orders a bread on their phone, and the bakery sees the order with its time.', steps: STEPS,
  way: [
    { step: 'wishes', at: at(-1, 9), by: by('ada') }, { step: 'ready', at: at(-1, 9, 20), by: by('ada') }, { step: 'work', at: at(-1, 13), by: by('kim') }, { step: 'review', at: at(-1, 16), by: by('kim') }, { step: 'checked', at: at(-1, 19, 6), by: {} }, { step: 'safe', at: at(-1, 19, 7), by: {} },
    { step: 'read', at: at(-1, 20), by: by('ada', 'some-model') }, { step: 'merged', at: at(-1, 20, 10), by: by('ada') }, { step: 'tried', at: at(-1, 20, 20), by: {} }, { step: 'built', at: at(-1, 20, 30), by: by('ada') },
  ],
  looked: [{ name: 'security.secrets', state: 'measured', value: 0, of: 0 }, { name: 'security.known', state: 'measured', value: 0, of: 31 }],
  hands: [{ ...by('kim', 'gpt-5.5'), built: true, since: at(-1, 13), until: at(-1, 19), tokens: 930_400, uses: [{ activity: 'build', in: 700_000, out: 30_400 }, { activity: 'rework', in: 190_000, out: 10_000 }] }],
  models: { 'gpt-5.5': 'GPT 5.5', 'some-model': 'Some Model' }, asked: { to: 'person', by: by('ada'), at: at(0, 9, 40), words: 'Order a bread **on your phone**, and look whether the bakery has it.' },
  second_reader: { now: { state: 'passed', who: 'ada', at: at(-1, 20), commit: 'abcdef01' } },
  poker: { at: at(-1, 9, 20), points: 8, cards: [
    { question: 'count', model: 'Opus 5.6', card: '3', round: 1, because: 'One page and a list.' }, { question: 'compare', model: 'GPT 5.5', card: '8', round: 1, because: 'Nobody has chosen a time here yet.' },
    { question: 'count', model: 'Opus 5.6', card: '5', round: 2, because: 'The hours of the bakery were not in my count.' }, { question: 'compare', model: 'GPT 5.5', card: '8', round: 2, because: 'It is still above the page of the bakery.' },
  ] },
  pulls: [{ number: 21, url: `${REPO}/pulls/21`, commit: 'abc', into: 'main', merged: true, title: 'Orders with a time', files: '7', added: 210, removed: 34 }],
  talk: [{ id: 1, at: at(-1, 12), agent: 'ada', text: 'The times come from the hours of the bakery.' }],
};
const nine = { steps: STEPS, way: [{ step: 'work', at: at(0, 8), by: by('kim') }, { step: 'safe', at: at(0, 9, 12), by: {} }, { step: 'checks_failed', at: at(0, 9, 14), by: {} }], looked: [], round, again: { times: 2, tokens: 410_000 } };

/** Bookshop has this board, and what can be asked of its tickets. more: what of the board is different. */
export function tables(state: State, more: Record<string, any> = {}) {
  const all = cards();
  state.boards = { bookshop: { server: 'Gitea', steps: STEPS, epics: EPICS, cards: all, sprint: { from: at(0, 8), until: at(0, 12), hours: 4, promise: 19, kept: 3, goal: 7, promised: [9, 8, 7, 5], added: [] }, ...more } };
  state.sheets = { 7: sheetOf(REPO, all.find((c) => c.number === 7), seven, 'Gitea', EPICS), 9: sheetOf(REPO, all.find((c) => c.number === 9), nine, 'Gitea', EPICS) };
  state.courses.bookshop = { ...openOf('shop'), sprints: { hours: 4, zone: 'Asia/Muscat', all: PAST } };
  state.progress.bookshop = { ...state.progress.bookshop, repo: REPO, server: 'Gitea', checks: { rounds: [round], where: { place: 'box', kind: 'cluster', words: '', ran: 'The cluster in the hall' }, clusters: [{ id: 'k1', name: 'The cluster in the hall' }], settings: { at: 'k1' } } };
  return all;
}
/** What the daemon answers of it. null: an Agenity that does not give its board to a phone. */
export function boardOf(state: State, name: string, all: boolean): [number, object] {
  const is = state.boards?.[name];
  if (!state.boards) return [404, { error: 'A phone cannot ask for this.' }];
  if (is === 'fails') return [500, { error: 'The daemon does not answer now.' }];
  return [200, is ? tableOf(REPO, is, all) : { repo: '' }];
}
