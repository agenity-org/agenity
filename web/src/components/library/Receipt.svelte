<!-- Receipt: what was forgotten, and what of it Agenity could not reach. The daemon says both. -->
<script>
  import { say, w } from '../../words/index.js';
  let { receipt } = $props();
  const t = w.mine;
</script>

<div role="status">
  <p>{t.gone(receipt.things, receipt.files, say)}</p>
  {#if receipt.stays?.length}
    <h3>{t.stays}</h3>
    <ul>{#each receipt.stays as s (s)}<li>{t.stay[s] || s}</li>{/each}</ul>
  {/if}
</div>

<style>
  h3 { margin: var(--s4) 0 var(--s1); }
  ul { padding-inline-start: 1.2em; }
  li + li { margin-top: var(--s2); }
</style>
