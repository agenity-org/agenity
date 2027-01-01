<!--
  Looks: who looks at the work before it counts as done, how often that was in the last days, how often it found something, and how many tokens one look of an agent
  takes (docs/adr/0081). Who has not looked is not there, and a program has no tokens.

    looks    { days, by: [{ who, times, found, each }] }, from the daemon
-->
<script>
  import Panel from './Panel.svelte';
  import { w as words } from '../../words/index.js';
  let { looks } = $props();
  const w = words.once;
</script>

<Panel title={w.looks} data-testid="looks">
  {#if looks.by.length}
    <ul role="list" aria-label={w.looks}>
      {#each looks.by as one (one.who)}
        <li><span class="who">{w.who[one.who] ?? one.who}<small>{w.looked(one.who, one.times)}</small></span>{' '}<span class="what"><b class:none={!one.found}>{w.found(one.found)}</b>{#if one.each}{' '}<small>{w.one(one.each)}</small>{/if}</span></li>
      {/each}
    </ul>
    <p>{w.looksSays(looks.days)}</p>
  {:else}<p>{w.looksNone(looks.days)}</p>{/if}
</Panel>

<style>
  ul { margin: 0; padding: 0; list-style: none; }
  li { display: flex; justify-content: space-between; align-items: center; gap: var(--s3); min-height: 46px; }
  .who, .what { display: grid; min-width: 0; overflow-wrap: anywhere; font-variant-numeric: tabular-nums; }
  .what { text-align: end; }
  small { font-size: var(--small); color: var(--soft); }
  .none { font-weight: inherit; color: var(--soft); }
</style>
