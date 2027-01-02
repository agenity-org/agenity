// The numbers of the work (GET /api/v1/progress, docs/adr/0066): how much is left of all of it, what moved, the plan and how it ends. The daemon
// counts them (internal/ledger). Here they are only read again when something may be new, and they go with the page through the past.
import { untrack } from 'svelte';
import { watchHome } from './home.svelte.js';
import { known } from './kept.svelte.js';
import { seen } from './moment.svelte.js';
import { numbersAt } from './numbers.js';

export { SPANS, numbersAt, toneOf } from './numbers.js';

/**
 * Follows the numbers while the component is there. `project` is a function, null for all of them. `is` is the last answer, and `waits` says that it is
 * of another moment than the page shows. `gone`: there is no such project any more. `address`: what is asked, else the numbers.
 */
export function followNumbers(project, address = numbersAt) {
  let is = $state.raw({ of: undefined, at: 0, got: null }), trouble = $state(''), gone = $state(false), late = $state(false), watch = null;
  const other = $derived(!!is.got && is.at !== seen());
  $effect(() => {
    is;
    late = false;
    if (!other) return;
    const soon = setTimeout(() => { late = true; }, 300);
    return () => clearTimeout(soon);
  });
  $effect(() => {
    const of = project();
    is = { of, at: 0, got: known(address(of))?.value ?? null }; // what it said when the person was here last
    trouble = '';
    gone = false;
    const mine = (watch = watchHome(of, (got, why, over, at) => {
      gone = !!over;
      if (got) is = { of, at, got };
      trouble = over ? '' : why;
    }, untrack(seen), address));
    const minute = setInterval(() => { if (!seen()) mine.again(); }, 60_000); // the day goes on, also where nothing happens
    return () => { clearInterval(minute); mine.end(); };
  });
  $effect(() => watch?.goTo(seen()));
  return {
    get is() { return is.got; },
    get of() { return is.of; },
    get waits() { return other && (late || !!trouble || !is.at !== !seen()); },
    get trouble() { return trouble; },
    get gone() { return gone; },
    again: () => watch?.again(),
  };
}
