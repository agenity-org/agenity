<!--
  Bar: how much of something is used or done. The numbers always stand beside it: the bar alone says nothing exact.

    label   of what: "Memory"
    part    0 to 1
    says    the number in words: "1.1 of 4 GB"
    more    what follows from it
    needs   it is so full that this person has to do something: red
    bare    the bar alone, where a row says the number already
-->
<script>
  let { label, part, says, more = '', needs = false, bare = false } = $props();
  const percent = $derived(Math.round(Math.min(1, Math.max(0, part || 0)) * 100));
</script>

<div class="bar" class:bare>
  {#if !bare}<span class="label">{label}</span><span>{says}</span>{/if}
  <div class="track" role="meter" aria-label={label} aria-valuemin="0" aria-valuemax="100" aria-valuenow={percent} aria-valuetext={says}><i class:needs style:width="{percent}%"></i></div>
  {#if more}<span class="more">{more}</span>{/if}
</div>

<style>
  .bar { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--s1) var(--s3); padding: var(--s2) 0; overflow-wrap: anywhere; }
  .bare { width: 7rem; padding: 0; }
  .label { font-weight: var(--w-strong); }
  .track { grid-column: 1 / -1; height: 10px; border-radius: var(--round-full); background: var(--tint); box-shadow: inset 0 0 0 1px var(--line); overflow: hidden; }
  i { display: block; height: 100%; border-radius: inherit; background: var(--sun); transition: width var(--slow); }
  .needs { background: var(--red); }
  .more { grid-column: 1 / -1; font-size: var(--small); color: var(--soft); }
</style>
