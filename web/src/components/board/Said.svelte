<!--
  Said: what agents have said of the size of a ticket: each card with its reason, how they came to it, what is missing where nobody could say it, and the first
  cards where they were far apart.

    poker   see board.Sheet of the daemon
-->
<script>
  import { finalCards } from '../../lib/board.svelte.js';
  import w from '../../words/board.js';
  let { poker } = $props();
  const last = $derived(finalCards(poker)), first = $derived(poker.cards.filter((c) => !last.includes(c)));
</script>

{#snippet cast(all)}
  <ul class="cast" role="list">
    {#each all as c, i (i)}
      <li><span class="card"><span class="heard">{w.aCard}</span> {c.card}</span><p><b>{w.looked(c.question)}</b> {c.because || w.noReason}<span class="soft">{c.model}</span></p></li>
    {/each}
  </ul>
{/snippet}

{@render cast(last)}
<p class="soft">{w.voted(poker, first, last)}</p>
{#if poker.missing?.length}
  <p class="gap"><b>{w.lacks}</b></p>
  <ul>{#each poker.missing as m, i (i)}<li>{m}</li>{/each}</ul>
{/if}
{#if first.length}<details><summary>{w.firstCards}</summary>{@render cast(first)}</details>{/if}
{#if poker.like}<p class="gap">{w.like(poker.like)}</p>{/if}

<style>
  .soft { color: var(--soft); font-size: var(--small); }
  .gap { margin-top: var(--s2); }
  .cast { display: grid; gap: var(--s2); margin: var(--s2) 0; padding: 0; list-style: none; }
  .cast li { display: grid; grid-template-columns: 56px 1fr; gap: var(--s3); align-items: start; }
  .card { display: grid; place-items: center; min-height: 52px; border: var(--size-stroke) solid var(--ink); font-size: 1.375rem; font-weight: var(--w-head); font-variant-numeric: tabular-nums; line-height: 1; }
  .cast p { min-width: 0; overflow-wrap: anywhere; }
  .cast .soft { display: block; }
  details { margin-top: var(--s1); }
  summary { display: flex; align-items: center; min-height: var(--size-tap); cursor: pointer; font-weight: var(--w-strong); text-decoration: underline; text-underline-offset: 3px; }
</style>
