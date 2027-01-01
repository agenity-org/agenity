// The one filter of the page (docs/adr/0074). It stands above every page (frame/Filter.svelte): the project, and the kinds that the page below it hands in
// here. What is chosen is in the address and nowhere else, so a page goes on reading here.asks, and a link shows the same.
import { untrack } from 'svelte';
import { comesBack, here, sift } from './here.svelte.js';
import { w } from '../words/index.js';

let given = $state.raw([]), single = $state.raw([]); // given: for each page that is open, all of its kinds

/**
 * What a page has to choose from, as long as it is there: offers(() => [kind, ...]). A kind:
 *   id         its name in the address
 *   label      "Kind"
 *   options    [{ id, label, count, title }]; count is how many there are of it, title what it means
 *   every      what it says where nothing is chosen: "Every kind"
 *   usual      the option that holds where nothing is chosen, '' without one
 *   value      what is chosen, where the address alone does not say it
 *   onchange   (id), where more changes with it than its name in the address
 *   ofProject  its options are those of one project, so what is chosen goes with that project
 *   order      it says in which order things stand, and not which ones
 *   word       one writes it: it has no options, and its label says where the words are looked for
 *   first      it stands before the others: it is of the whole page, and they are of the part that is open
 *   linked     the links of the page carry it, so it does not come back by itself
 */
export function offers(kinds) {
  let mine = null;
  $effect(() => {
    const now = kinds(), before = mine; // in the page's own effect: nobody reads them when it has gone
    mine = now;
    untrack(() => { given = before ? given.map((one) => (one === before ? now : one)) : [...given, now]; });
  });
  $effect(() => () => { given = given.filter((one) => one !== mine); });
  $effect(() => comesBack(kinds().filter((kind) => !kind.linked).map((kind) => kind.id)));
}

/** The page that is open is about one project, also while none is chosen: aboutOne(() => tab === 'code'). Then the filter says which one. */
export function aboutOne(is) {
  $effect(() => {
    if (!is()) return;
    const mine = {};
    untrack(() => { single = [...single, mine]; });
    return () => { single = single.filter((one) => one !== mine); };
  });
}

function whole(kind) {
  const usual = kind.usual ?? '', value = kind.value ?? (here.asks[kind.id] || usual);
  const options = kind.every ? [{ id: usual, label: kind.every }, ...kind.options] : kind.options ?? [];
  return {
    ...kind, usual, value, options, chosen: value !== usual,
    says: kind.word ? value && w.filter.says(value) : options.find((o) => o.id === value)?.label ?? value,
    take: (id) => (kind.onchange ? kind.onchange(id) : sift({ [kind.id]: id === usual ? '' : id })),
  };
}
const all = $derived(given.flat().map(whole).sort((a, b) => !!b.first - !!a.first));

export const filter = {
  /** The kinds of the page that is open. */
  get kinds() { return all; },
  /** The open page is about one project. */
  get one() { return single.length > 0; },
  /** What of it stays when one looks at the same page of another project. */
  get stays() { return Object.fromEntries(all.filter((kind) => !kind.ofProject).map((kind) => [kind.id, here.asks[kind.id]])); },
};
