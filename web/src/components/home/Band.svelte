<!--
  Band: since when a person looks, and what has moved since then: done, came in, and how much less is left. Whatever they choose holds for the
  picture, the table and the list below it as well.

    got      the numbers, from the daemon
    sum      whose: one project, or all of them together. null when there is nothing that adds up
    span     visit, today or week
    spans    those that there are: a moment that is over has no last visit
    onspan   (span)
-->
<script>
  import Choice from './Choice.svelte';
  import { whenWas } from '../../lib/home.svelte.js';
  import { moves } from '../../lib/moment.svelte.js';
  import { w as words } from '../../words/index.js';
  let { got, sum, span, spans, onspan } = $props();
  const w = words.home.numbers;
  const moved = $derived(sum?.moved?.[span]);
  const names = $derived(got.past ? w.spansThen : got.first_visit ? { ...w.spans, visit: w.spans.first } : w.spans), when = $derived(got.since[span] ? whenWas(got.since[span], Date.parse(got.now), true) : '');
  const since = $derived(got.past ? w.fromThen[span] : span === 'visit' && got.first_visit ? w.from.first(when) : w.from[span](when));
  const also = $derived(moved ? w.also(moved, sum.unit) : '');

  // While a hand moves the point below, other numbers need one line more or less: the room stays, so the picture stays under the hand.
  let band = $state(), held = $state(0);
  $effect(() => { held = moves() ? held || band.getBoundingClientRect().height : 0; });
</script>

<div class="band" bind:this={band} style:height={held ? `${held}px` : undefined} data-testid="band">
  <Choice label={w.since} options={spans.map((id) => ({ id, label: names[id] }))} value={span} onpick={onspan} />
  <p aria-live="polite">
    {#if moved}
      {@const [more, left] = w.change(moved.left)}
      {#each [w.done(moved.done, sum.unit), w.came(moved.came)] as [n, what] (what)}<span><b>{n}</b> {what}<i class="heard">, </i></span>{/each}
      <span><b class:good={moved.left < 0} class:late={moved.left > 0}>{more}</b> {left}</span>
    {/if}
    <span class="since">{since}</span>
  </p>
  {#if also}<p class="also">{also}</p>{/if}
</div>

<style>
  .band { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s5); }
  p { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 var(--s4); }
  span { position: relative; white-space: nowrap; }
  b { font-size: var(--name); font-weight: var(--w-head); font-variant-numeric: tabular-nums; }
  .good { color: var(--good); }
  .late { color: var(--warn); }
  .since, .also { color: var(--soft); font-size: var(--small); }
  .since { white-space: normal; }
  .also { flex-basis: 100%; }
</style>
