<!--
  Poker: how big a ticket is and who said so: each card with its reason, the first cards where they were far apart, what
  is missing where nobody could say it, and the cards for the person, whose word counts. It stands in the sheet.

    sheet     see board.Sheet of the daemon
    onsize    the person has chosen a card. It may take its time, and the row stays until it is done
    lies      the cards lie there from the start: whoever came here came to say it
    may       their word counts here; who only looks at a project reads what others said
-->
<script>
  import { tick } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import w from '../../words/board.js';

  let { sheet, onsize = async () => {}, lies = false, may = true } = $props();
  const card = $derived(sheet.card), poker = $derived(sheet.poker);
  const talked = $derived(!!poker?.cards.some((c) => c.round > 1));
  const first = $derived(talked ? poker.cards.filter((c) => c.round === 1) : []);
  const last = $derived((poker?.cards ?? []).filter((c) => !talked || c.round > 1));

  let asks = $state(false), sends = $state(0), row = $state(), opener = $state();
  async function begins() {
    asks = true;
    await tick();
    (row.querySelector('[aria-pressed="true"]') ?? row.querySelector('button')).focus();
  }
  async function ends() {
    asks = false;
    await tick();
    opener?.focus();
  }
  async function says(points) {
    sends = points;
    const done = await onsize(points);
    sends = 0;
    if (done !== false && !lies) await ends();
  }
</script>

{#snippet cast(all)}
  <ul class="cast" role="list">
    {#each all as c, i (i)}
      <li><span class="card"><span class="heard">{w.aCard}</span> {c.card}</span><p><b>{w.looked(c.question)}</b> {c.because || w.noReason}<span class="soft">{c.model}</span></p></li>
    {/each}
  </ul>
{/snippet}

<section aria-labelledby="ticket-poker" data-testid="poker">
  <h3 id="ticket-poker">{w.size(card, poker, sheet.yours, sheet.several)}</h3>
  {#if sheet.yours}<p>{w.yourSize(card, poker, sheet.several)}</p>{/if}
  {#if poker}
    {#if !sheet.yours && !card.guessed && poker.points !== card.points}<p>{w.sizedSince(poker)}</p>{/if}
    {@render cast(last)}
    <p class="soft">{w.voted(poker, first, last)}</p>
    {#if poker.missing?.length}
      <p class="gap"><b>{w.lacks}</b></p>
      <ul>{#each poker.missing as m, i (i)}<li>{m}</li>{/each}</ul>
    {/if}
    {#if first.length}<details><summary>{w.firstCards}</summary>{@render cast(first)}</details>{/if}
    {#if poker.like}<p class="gap">{w.like(poker.like)}</p>{/if}
  {:else if !sheet.yours}<p class="soft">{card.guessed ? w.noVote(card, sheet.voices) : w.notVoted}</p>{/if}

  {#if !may}{#if lies}<p class="gap">{w.sizeOthers}</p>{/if}
  {:else if card.column !== 'proven'}
    {#if asks || lies}
      <div class="asks" role="group" aria-labelledby="ticket-size" aria-describedby="ticket-size-why">
        <p id="ticket-size"><b>{w.sizeAsk}</b></p>
        <div class="row" bind:this={row}>
          {#each w.cards as p (p)}<Button aria-pressed={sheet.yours && card.points === p} label={w.points(p)} busy={sends === p} disabled={!!sends && sends !== p} onclick={() => says(p)}>{p}</Button>{/each}
          {#if !lies}<Button disabled={!!sends} onclick={ends}>{w.cancel}</Button>{/if}
        </div>
        <p id="ticket-size-why" class="soft">{w.sizeWhy}</p>
      </div>
    {:else}<div class="gap"><Button bind:element={opener} onclick={begins}>{sheet.yours ? w.sizeAgain : w.sizeYourself}</Button></div>{/if}
  {/if}
</section>

<style>
  h3 { margin: var(--s4) 0 var(--s1); }
  .soft { color: var(--soft); font-size: var(--small); }
  .gap { margin-top: var(--s2); }
  .cast { display: grid; gap: var(--s2); margin: var(--s2) 0; padding: 0; list-style: none; }
  .cast li { display: grid; grid-template-columns: 56px 1fr; gap: var(--s3); align-items: start; }
  .card { display: grid; place-items: center; min-height: 52px; border: var(--size-stroke) solid var(--ink); font-size: 1.375rem; font-weight: var(--w-head); font-variant-numeric: tabular-nums; line-height: 1; }
  .cast p { min-width: 0; overflow-wrap: anywhere; }
  .cast .soft { display: block; }
  details { margin-top: var(--s1); }
  summary { display: flex; align-items: center; min-height: var(--size-tap); cursor: pointer; font-weight: var(--w-strong); text-decoration: underline; text-underline-offset: 3px; }
  .asks { display: grid; gap: var(--s2); margin-top: var(--s3); padding-top: var(--s3); border-top: 1px solid var(--line); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); }
</style>
