// The rules of the one filter (docs/adr/0074, 0089), for the page (filter.svelte.js, frame/Filter.svelte) and for the phone (mobile/app/src/filter.ts).
// What a kind is stands in filter.svelte.js.
import words from '../words/filter.js';

/** The kind that every place has. */
export const PROJECT = 'project';
/** From more options than this on there is a field to find one. */
export const MANY = 5;
/** So many projects stand on top, where one tap takes them. */
export const FEW = 3;

/** A kind with what is chosen of it. asks: what is chosen, by the names of the kinds. set: takes another one. */
export function whole(kind, asks, set) {
  const usual = kind.usual ?? '', value = kind.value ?? (asks[kind.id] || usual);
  const options = kind.every ? [{ id: usual, label: kind.every }, ...kind.options] : kind.options ?? [];
  return {
    ...kind, usual, value, options, chosen: value !== usual,
    says: kind.word ? value && words.says(value) : options.find((o) => o.id === value)?.label ?? value,
    take: (id) => (kind.onchange ? kind.onchange(id) : set({ [kind.id]: id === usual ? '' : id })),
  };
}
/** What is of the whole page stands before what is of the part that is open. */
export const inOrder = (kinds) => [...kinds].sort((a, b) => !!b.first - !!a.first);
/** What of it stays when one looks at the same page of another project. */
export const stays = (kinds, asks) => Object.fromEntries(kinds.filter((kind) => !kind.ofProject).map((kind) => [kind.id, asks[kind.id]]));

/** How well a name fits: where a word of it begins like this, better than somewhere in it. */
const fitsTo = (text, asked) => { const i = text.toLowerCase().indexOf(asked); return i < 0 ? 0 : !i || /[\s\-./#]/.test(text[i - 1]) ? 2 : 1; };
/** What is found with these letters, the best first: options ({ of, o, label }), in `kind` or in all of them, and the kinds themselves ({ of, label }).
 *  @param {string} looks @param {any[]} kinds @param {any[]} orders @param {any} kind */
export function finds(looks, kinds, orders = [], kind = null) {
  const asked = looks.trim().toLowerCase(), word = kinds.find((of) => of.word);
  if (!asked) return [];
  const values = (kind ? [kind] : [...kinds, ...orders]).flatMap((of) => of.options?.map((o) => ({ of, o, label: o.label, good: fitsTo(o.label, asked) || fitsTo(o.id, asked) })) ?? []);
  const names = kind ? [] : kinds.filter((of) => !of.word).map((of) => ({ of, label: of.label, good: fitsTo(of.label, asked) }));
  return [...[...values, ...names].filter((is) => is.good).sort((a, b) => b.good - a.good).slice(0, 12), ...(word && !kind ? [{ of: word, o: { id: looks.trim() }, label: words.inIt(looks.trim()) }] : [])];
}
/** The projects that stand on top: the ones used last, else the ones that the person keeps there. */
export function shortcuts(used, starred, now) {
  const last = used.filter((name) => name !== now).slice(0, FEW - 1);
  return { last, first: last.length ? last : starred.filter((name) => name !== now).slice(0, FEW) };
}
