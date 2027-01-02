<!-- Full: how much of an account is used, as a small bar with its number beside it. `of` says of what: "of this week". -->
<script>
  import { w } from '../../words/index.js';
  let { name, used, of = '' } = $props();
  const t = w.connectors, percent = $derived(Math.round(Math.min(100, Math.max(0, used)))), says = $derived([t.used(percent), of].filter(Boolean).join(' '));
</script>

<span class="full"><span class="track" role="meter" aria-label={t.usedOf(name)} aria-valuemin="0" aria-valuemax="100" aria-valuenow={percent} aria-valuetext={says}><i class:needs={percent >= 95} style:width="{percent}%"></i></span><span class="number" class:long={of}>{says}</span></span>

<style>
  .full { flex: none; display: inline-flex; align-items: center; gap: var(--s2); color: var(--soft); font-size: var(--small); }
  .track { width: 54px; height: 8px; border-radius: var(--round-full); background: var(--tint); box-shadow: inset 0 0 0 1px var(--line); overflow: hidden; }
  i { display: block; height: 100%; border-radius: inherit; background: var(--sun); }
  .needs { background: var(--red); }
  .number { min-width: 2.6em; text-align: end; }
  .long { min-width: 9em; text-align: start; }
</style>
