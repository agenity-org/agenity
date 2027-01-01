<!-- PastBar: the page shows an earlier moment. It says which, that nothing can be changed there, goes on from day to day, and leads back. -->
<script>
  import { tick } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import { courseOf } from '../../lib/courses.svelte.js';
  import { backToNow, daysOn, isPast, moves, seen } from '../../lib/moment.svelte.js';
  import { project } from '../../lib/project.svelte.js';
  import { w as words } from '../../words/index.js';
  const w = words.state;
  let says = $state(''), timer;
  const first = $derived(courseOf(project.now)?.course?.at[0] ?? 0); // before it there is nothing of this project
  // With the bar goes what they have pressed. The keyboard is then where one begins to go back.
  const leaves = (does) => { does(); tick().then(() => { if (!isPast() && document.activeElement === document.body) document.getElementById('back-in-time')?.focus({ preventScroll: true }); }); };
  async function copy() {
    clearTimeout(timer);
    try { await navigator.clipboard.writeText(location.href); says = w.copied; } catch { says = w.notCopied; }
    timer = setTimeout(() => (says = ''), 4000);
  }
</script>

{#if isPast() && !moves()}
  <section class="past" aria-label={w.past} data-testid="past">
    <p><span class="day"><Button sign="back" label={w.earlier} disabled={first > 0 && seen() <= first + 1000} onclick={() => daysOn(-1, first)} id="a-day-earlier" /><b aria-live="polite">{w.pastBar(seen())}</b><Button sign="next" label={w.later} onclick={() => leaves(() => daysOn(1))} /></span> <span>{w.pastReadOnly} <i>{w.onlyNow}</i></span></p>
    <div><Button onclick={copy}>{says || w.copyLink}</Button><i role="status">{says}</i><Button onclick={() => leaves(backToNow)}>{w.backToNow}</Button></div>
  </section>
{/if}

<style>
  /* What stands on the bar uses the same names as everywhere: its ground is red, its ink the ground of the page. */
  .past { --bar: var(--red); --words: var(--ground); flex: none; display: flex; align-items: center; justify-content: space-between; gap: var(--s1) var(--s3); padding: var(--s1) var(--s4); background: var(--bar); }
  .past > * { --ground: var(--bar); --ink: var(--words); color: var(--ink); }
  p { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--s3); line-height: 1.3; }
  .day { display: inline-flex; align-items: center; margin-inline-start: calc(-1 * var(--s3)); font-size: inherit; }
  b { margin-inline: var(--s2); font-variant-numeric: tabular-nums; } /* room for the ring of who is at the button beside it */
  span { font-size: var(--small); }
  i { font-style: normal; }
  [role='status'] { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); } /* the button says it to who sees it */
  div { flex: none; display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--s1) var(--s2); }
  @media (max-width: 719px) { i { display: none; } .past { flex-wrap: wrap; } }
</style>
