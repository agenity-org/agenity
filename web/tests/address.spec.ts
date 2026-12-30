// The addresses of the page (docs/adr/0034): what each says, where an old one leads, and what one with a mistake does. No page is needed for it.
import { expect, test } from '@playwright/test';
import { PLACES, lead, read, write } from '../src/lib/address.js';

const is = (place: string, what = '', part = '') => ({ place, what, part });

test('what is written is read again, whatever a name holds', () => {
  for (const name of ['tester', 'my agent', 'a/b', 'ä ö', '100%', '#7', '?x=1', '..', 'home', "it's"]) {
    expect(read(write('agent', name)), name).toEqual(is('agent', name));
    expect(read(write('agent', name, 'files')), name).toEqual(is('agent', name, 'files'));
    expect(new URL(write('watch', name), 'http://x/app/?project=shop').search, 'it stays behind the #').toBe('?project=shop');
  }
  for (const [what, part] of [['why rial', ''], ['why rial', 'adr/0034'], ['', 'adr/0034']]) expect(read(write('library', what, part)), `${what} ${part}`).toEqual(is('library', what, part));
  expect(write('home')).toBe('#/');
  expect(write('board')).toBe('#/board');
  for (const [place, has] of Object.entries(PLACES) as [string, { what?: true | 'must' }][]) {
    const what = has.what === 'must' ? 'x' : '';
    expect(read(write(place, what)), place).toEqual(is(place, what));
  }
});

test('an address that names no place is none', () => {
  for (const wrong of ['', '#board', '#/nothing', '#/agent', '#/agent/', '#/ticket', '#/board/7', '#/agent/ann/costs', '#/agent/ann/files/more', '#/constructor', '#/toString/x']) expect(read(wrong), wrong).toBeNull();
  expect(read('#/agent/%E0%A4%A')).toEqual(is('agent', '%E0%A4%A')); // cut off in the middle of a letter
});

test('an address of before leads to where the same stands now', () => {
  const now: [string, object][] = [
    ['', is('home')], ['#', is('home')], ['#chat', is('talk')], ['#project', is('state')], ['#team-room', is('room')], ['#talk', is('room')], ['#board', is('board')],
    ['#agents', is('watch', 'agents')], ['#work', is('watch', 'agents')], ['#terminal', is('watch', 'terminal')], ['#changes', is('watch', 'changes')], ['#My-Corner', is('watch', 'my-corner')],
    ['#mesh', is('team')], ['#tasks', is('team')], ['#settings', is('more')],
  ];
  for (const [old, place] of now) expect(lead(old), old).toEqual(place);
});

test('with a mistake in it, it leads as far as it can be read', () => {
  const near: [string, object][] = [
    ['#/board/7', is('board')], ['#/agent/ann/costs', is('agent', 'ann')], ['#/agent', is('team')], ['#/ticket', is('board')], ['#/document', is('library')],
    ['#/settings', is('more')], ['#/nothing/x', is('home')], ['#/constructor', is('home')], ['#/home', is('home')],
  ];
  for (const [wrong, place] of near) expect(lead(wrong), wrong).toEqual(place);
});
