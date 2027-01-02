// The addresses of the page (docs/adr/0034, 0064, 0078): what each says, where an old one leads, and what one with a mistake does. No page is needed for it.
import { expect, test } from '@playwright/test';
import { PLACES, below, lead, read, write } from '../src/lib/address.js';

const is = (place: string, what = '', part = '') => ({ place, what, part });
const places = Object.entries(PLACES) as [string, { bar: string; what?: true | 'must'; tabs?: string[]; parts?: string[] | 'any'; over?: string }][];

test('what is written is read again, whatever a name holds', () => {
  for (const name of ['tester', 'my agent', 'a/b', 'ä ö', '100%', '#7', '?x=1', '..', 'home', "it's"]) {
    expect(read(write('agents', 'terminal', name)), name).toEqual(is('agents', 'terminal', name));
    expect(read(write('agents', 'chat', name)), name).toEqual(is('agents', 'chat', name));
    expect(read(write('inbox', 'asked', name)), name).toEqual(is('inbox', 'asked', name));
    expect(new URL(write('watch', name), 'http://x/app/?project=shop').search, 'it stays behind the #').toBe('?project=shop');
  }
  for (const [what, part] of [['why rial', ''], ['why rial', 'adr/0034'], ['', 'adr/0034']]) expect(read(write('map', what, part)), `${what} ${part}`).toEqual(is('map', what, part));
  expect(write('home')).toBe('#/');
  expect(write('home', 'cost')).toBe('#/home/cost');
  expect(write('board')).toBe('#/board');
  for (const [place, has] of places) {
    const what = has.what === 'must' ? 'x' : '';
    expect(read(write(place, what)), place).toEqual(is(place, what));
  }
});

test('each tab has an address, and the first one has that of its page', () => {
  for (const [place, { tabs = [], parts }] of places) for (const [i, tab] of tabs.entries()) {
    expect(write(place, tab), `${place} ${tab}`).toBe(i ? `#/${place}/${tab}` : write(place));
    expect(read(write(place, tab)), `${place} ${tab}`).toEqual(is(place, i ? tab : ''));
    if (parts === 'any') expect(read(write(place, tab, 'a/7')), `${place} ${tab}`).toEqual(is(place, tab, 'a/7'));
  }
  expect(write('inbox', '', 'q7'), 'one thing in the first tab names it').toBe('#/inbox/open/q7');
});

test('what lies over a page says over which one, and each name that is lit is one of the menu', () => {
  for (const [place, { over, bar }] of places) {
    if (over) expect(read(write(below(place).place, below(place).what)), place).not.toBeNull();
    expect(['home', 'inbox', 'agents', 'board', 'library', 'users', 'connectors', 'places', 'rules', 'records', 'me', 'more'], place).toContain(bar);
  }
});

test('a step of a ticket and a job of the connectors have an address', () => {
  expect(read('#/ticket/7/safe')).toEqual(is('ticket', '7', 'safe'));
  expect(write('ticket', '7', 'rolled_out')).toBe('#/ticket/7/rolled_out');
  for (const id of ['code', 'place', 'checks', 'tests', 'sign-in']) expect(read(`#/connectors/job/${id}`)).toEqual(is('connectors', 'job', id));
});

test('an address that names no place is none', () => {
  for (const wrong of ['', '#board', '#/nothing', '#/watch', '#/ticket', '#/ticket/7/x', '#/board/7', '#/agents/ann', '#/agents/chat/ann/more', '#/chat', '#/team', '#/room', '#/agent/ann', '#/constructor', '#/toString/x', '#/places/all/x', '#/connectors/add/voice/x', '#/me/x']) expect(read(wrong), wrong).toBeNull();
  expect(read('#/agents/chat/%E0%A4%A')).toEqual(is('agents', 'chat', '%E0%A4%A')); // cut off in the middle of a letter
});

const MOVED: [string, object][] = [
  // until 0.38.1
  ['#/state', is('home')], ['#/talk', is('agents')], ['#/talk/my%20agent', is('agents', 'chat', 'my agent')], ['#/mine', is('library', 'memory')], ['#/mine/prices', is('library', 'memory', 'prices')],
  ['#/library', is('library')], ['#/library/why%20rial', is('map', 'why rial')], ['#/library/why%20rial/adr%2F0034', is('map', 'why rial', 'adr/0034')], ['#/library//adr%2F0034', is('map', '', 'adr/0034')],
  ['#/inbox/q7', is('inbox', 'open', 'q7')], ['#/settings', is('more')], ['#/settings/nothing', is('more')], ['#/settings/constructor', is('more')],
  ['#/settings/appearance', is('me', 'appearance')], ['#/settings/voice', is('me', 'voice')], ['#/settings/accounts', is('me', 'accounts')], ['#/me/subscriptions', is('me', 'accounts')], ['#/settings/phones', is('me', 'devices')],
  ['#/settings/people', is('users')], ['#/people', is('users')], ['#/settings/roles', is('rules', 'roles')], ['#/people/roles', is('rules', 'roles')], ['#/settings/clusters', is('connectors', 'job', 'checks')], ['#/settings/checks', is('connectors', 'job', 'checks')], ['#/settings/costs', is('home', 'cost')],
  ['#/settings/runtime', is('rules', 'limits')], ['#/places/agents', is('rules', 'limits')], ['#/settings/skills', is('rules', 'skills')], ['#/places/skills', is('rules', 'skills')], ['#/settings/rules', is('rules', 'texts', 'project')], ['#/places/rules', is('rules', 'texts', 'project')], ['#/settings/about', is('me', 'about')],
  // Places was a page beside Connectors before docs/adr/0095
  ['#/places', is('connectors')], ['#/places/all', is('connectors')], ['#/places/about', is('me', 'about')], ['#/places/all/git', is('connectors', 'job', 'code')], ['#/places/all/agents', is('connectors', 'job', 'place')],
  ['#/places/all/checks', is('connectors', 'job', 'checks')], ['#/places/all/clusters', is('connectors', 'job', 'checks')], ['#/places/all/tests', is('connectors', 'job', 'tests')], ['#/places/all/release', is('connectors', 'job', 'release')],
  ['#/places/all/models', is('connectors', 'job', 'models')], ['#/places/all/voice', is('connectors', 'job', 'voice')], ['#/places/all/constructor', is('connectors')],
  // until 0.41: Chat and Team were two pages
  ['#/chat', is('agents')], ['#/chat/ann', is('agents', 'chat', 'ann')], ['#/room', is('agents', 'room')], ['#/room/7', is('agents', 'room', '7')],
  ['#/team', is('agents', 'terminal')], ['#/team/now', is('agents', 'terminal')], ['#/team/now/a1', is('agents', 'steps', 'a1')], ['#/team/now/run-r1', is('agents', 'steps', 'run-r1')], ['#/team/agents', is('agents', 'list')],
  ['#/team/scheduled', { ...is('agents', 'list'), asks: { state: 'scheduled' } }], ['#/team/events', { ...is('agents', 'list'), asks: { state: 'events' } }], ['#/team/kagent', { ...is('agents', 'list'), asks: { state: 'elsewhere' } }], ['#/team/finished', { ...is('agents', 'list'), asks: { state: 'finished' } }],
  ['#/team/scheduled/x1', is('agents', 'steps', 'x1')], ['#/team/finished/a1', is('agents', 'steps', 'a1')],
  ['#/agent/ann', is('agents', 'terminal', 'ann')], ['#/agent/ann/files', is('agents', 'results', 'ann')], ['#/agent/ann/about', is('agents', 'record', 'ann')], ['#/watch', is('agents', 'terminal')],
  // before 0.38
  ['', is('home')], ['#', is('home')], ['#chat', is('agents')], ['#project', is('home')], ['#team-room', is('agents', 'room')], ['#talk', is('agents', 'room')], ['#board', is('board')],
  ['#agents', is('watch', 'agents')], ['#work', is('watch', 'agents')], ['#terminal', is('watch', 'terminal')], ['#changes', is('watch', 'changes')], ['#My-Corner', is('watch', 'my-corner')],
  ['#mesh', is('agents', 'terminal')], ['#tasks', is('agents', 'terminal')], ['#settings', is('more')],
];
for (const [old, place] of MOVED) test(`an address of before leads to where the same stands now: ${old || '(none)'}`, () => { expect(lead(old)).toEqual(place); });

test('with a mistake in it, it leads as far as it can be read', () => {
  const near: [string, object][] = [
    ['#/board/7', is('board')], ['#/agent/ann/costs', is('agents', 'terminal', 'ann')], ['#/agent', is('agents')], ['#/agents/nothing', is('agents')], ['#/team/nothing', { ...is('agents', 'list'), asks: { state: 'elsewhere' } }], ['#/ticket', is('board')], ['#/document', is('library')],
    ['#/nothing/x', is('home')], ['#/constructor', is('home')], ['#/home', is('home')], ['#/people/nobody', is('users')], ['#/me/nothing', is('me')], ['#/records/audit/a/b', is('records')],
  ];
  for (const [wrong, place] of near) expect(lead(wrong), wrong).toEqual(place);
});
