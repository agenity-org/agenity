<!--
  Poker: how big a ticket is and who said so, in its sheet: the cards with their reasons, and the cards for the person, whose word counts.

    sheet     see board.Sheet of the daemon
    onsize    the person has chosen a card. It may take its time, and the row stays until it is done
    may       their word counts here; who only looks at a project reads what others said
-->
<script>
  import { tick } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import w from '../../words/board.js';
  import Said from './Said.svelte';

  let { sheet, onsize = async () => {}, may = true } = $props();
  const card = $derived(sheet.card), poker = $derived(sheet.poker);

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
    if (done !== false) await ends();
  }
</script>

<section aria-labelledby="ticket-poker" data-testid="poker">
  <h3 id="ticket-poker">{w.size(card, poker, sheet.yours, sheet.several)}</h3>
  {#if sheet.yours}<p>{w.yourSize(card, poker, sheet.several)}</p>{/if}
  {#if poker}
    {#if !sheet.yours && !card.guessed && poker.points !== card.points}<p>{w.sizedSince(poker)}</p>{/if}
    <Said {poker} />
  {:else if !sheet.yours}<p class="soft">{card.guessed ? w.noVote(card, sheet.voices) : w.notVoted}</p>{/if}

  {#if may && card.column !== 'proven'}
    {#if asks}
      <div class="asks" role="group" aria-labelledby="ticket-size" aria-describedby="ticket-size-why">
        <p id="ticket-size"><b>{w.sizeAsk}</b></p>
        <div class="row" bind:this={row}>
          {#each w.cards as p (p)}<Button aria-pressed={sheet.yours && card.points === p} label={w.points(p)} busy={sends === p} disabled={!!sends && sends !== p} onclick={() => says(p)}>{p}</Button>{/each}
          <Button disabled={!!sends} onclick={ends}>{w.cancel}</Button>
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
  .asks { display: grid; gap: var(--s2); margin-top: var(--s3); padding-top: var(--s3); border-top: 1px solid var(--line); }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); }
</style>
