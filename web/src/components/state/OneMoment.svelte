<!--
  OneMoment: a place that shows one moment, now or an earlier one (docs/adr/0037, point 5). Two rules hold here for all
  that stands in it, so that no part has to think of them:

  - At an earlier moment nothing in it acts. A link and what has `data-leads` (it opens something or goes to a moment) works
    as always. Every other button and field does nothing there, and the page says why: also one that is new, and one that
    stands there although it should not.
  - What cannot be drawn goes as a whole, and the place says so. Nothing of today is left under the time of another day.
-->
<script>
  import { untrack } from 'svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import { isPast, kept, moves, seen } from '../../lib/moment.svelte.js';
  import { flash } from '../../lib/says.svelte.js';
  import { w as words } from '../../words/index.js';
  let { children } = $props();
  const w = words.state;

  const PRESSED = 'button, input, select, textarea, form, [contenteditable], [role="button"]', LEADS = 'a[href], [data-leads]';
  function holds(e) {
    const on = isPast() && e.target.closest?.(PRESSED);
    if (!on || on.closest(LEADS)) return;
    if (e.type === 'keydown') {
      const button = on.matches('button, [role="button"]'), presses = ['Enter', ' '].includes(e.key);
      if (['Tab', 'Escape'].includes(e.key) || (!presses && (button || e.ctrlKey || e.metaKey))) return; // these belong to the page
      e.stopPropagation();
      if (!button) e.preventDefault(); // else the click comes, and says why
      return;
    }
    e.stopPropagation();
    e.preventDefault();
    flash(w.nothingActs);
  }
  const all = Object.fromEntries(['onclick', 'onkeydown', 'onsubmit', 'oninput', 'onchange', 'ondrop', 'onpaste'].map((on) => [`${on}capture`, holds]));

  let drawsAgain = null;
  function wrong(error, reset) {
    reportError(error);
    drawsAgain = reset;
    if (moves()) untrack(kept); // what the hand was on is gone
  }
  function again() { const draws = drawsAgain; drawsAgain = null; draws?.(); }
  $effect(() => { seen(); untrack(again); }); // another moment can be drawn
</script>

<div class="one" data-one-moment {...all}>
  <svelte:boundary onerror={wrong}>
    {@render children()}
    {#snippet failed(error)}<div class="failed" data-leads><Trouble title={isPast() ? w.notDrawnThen : w.notDrawn} why={w.notDrawnWhy(error?.message ?? String(error))} onagain={again} /></div>{/snippet}
  </svelte:boundary>
</div>

<style>
  .one { display: contents; }
  .failed { padding: var(--s5) var(--side); }
</style>
