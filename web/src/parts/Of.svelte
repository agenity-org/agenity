<!--
  Of: a number beside its whole: "12 of 44 points", and a thin line that is full at the whole. No number of progress stands anywhere without it.

    n       how many
    all     of how many. undefined or null: nobody knows, and it says so
    unit    (n) => the words for so many: "44 points"
    label   what is counted: "This sprint"
-->
<script>
  import { say, w } from '../words/index.js';
  let { n = 0, all = undefined, unit = (n) => say(n), label = '' } = $props();
  const known = $derived(typeof all === 'number' && Number.isFinite(all));
</script>

<div class="of">
  {#if label}<span class="label">{label}</span>{/if}
  <span class="words">{known ? w.parts.of(say(n), unit(all)) : w.parts.ofUnknown(unit(n))}</span>
  {#if known}<span class="track" aria-hidden="true"><i style:width="{all > 0 ? Math.min(100, (n / all) * 100) : 0}%"></i></span>{/if}
</div>

<style>
  .of { display: grid; gap: var(--s1); min-width: 0; }
  .label { color: var(--soft); font-size: var(--small); }
  .words { font-weight: var(--w-strong); font-variant-numeric: tabular-nums; }
  .track { display: block; height: 6px; border-radius: var(--round-full); background: var(--line); overflow: hidden; }
  i { display: block; height: 100%; border-radius: inherit; background: var(--sun); }
</style>
