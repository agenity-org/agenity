// The steps with a key of a repository (GET /api/v1/steps, docs/adr/0059), read as long as somebody looks at them, and more often while one runs.
import { untrack } from 'svelte';
import { onBack } from './line.svelte.js';
import { ask } from './setup.js';

const MOVES = ['asked', 'waits', 'makes', 'runs'];

/** of: () => the address of the repository, '' while there is none. To be called while a component is made. */
export function stepsAt(of) {
  let all = $state.raw(null), error = $state('');
  const repo = $derived(of()), moves = $derived(!!all?.runs.some((r) => MOVES.includes(r.state)));
  async function read() {
    const from = repo;
    if (!from) return;
    try { const got = await ask(`/steps?repo=${encodeURIComponent(from)}`); if (from === repo) { all = got; error = ''; } } catch (e) { if (from === repo) error = e.message; }
  }
  $effect(() => { void repo; untrack(() => { all = null; error = ''; read(); }); });
  $effect(() => onBack(read));
  $effect(() => { const again = setInterval(read, moves ? 4000 : 60_000); return () => clearInterval(again); });
  return { get all() { return all; }, get error() { return error; }, read };
}
