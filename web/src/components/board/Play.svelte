<!--
  Play: the person says how big a ticket is, and nobody has told them what the agents say (docs/adr/0082): the cards of the agents lie face down until the person has
  chosen one, or turns them over. Then all of them stand there with their reasons, and the person agrees with the agents, takes their own, or plays once more.

    sheet     see board.Sheet of the daemon
    onsize    (points) the size that counts now
-->
<script>
  import { tick } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import { finalCards } from '../../lib/board.svelte.js';
  import w from '../../words/board.js';
  import Said from './Said.svelte';

  let { sheet, onsize = async () => {} } = $props();
  const poker = $derived(sheet.poker), cards = $derived(finalCards(poker));
  let mine = $state(0), up = $state(false), sends = $state(0), what = $state();
  const asks = $derived(!up || (!mine && !poker?.points)); // who turned them over where no agent could say it says it now

  const first = async () => { await tick(); what?.querySelector('button')?.focus(); };
  function turns(points) { [mine, up] = [points, true]; return first(); }
  function again() { [mine, up] = [0, false]; return first(); }
  async function says(points) { sends = points; await onsize(points); sends = 0; }
</script>

<section aria-labelledby="ticket-size" data-testid="poker">
  <h3 id="ticket-size">{w.sizeAsk}</h3>
  {#if cards.length}
    <ul class="cards" role="list" aria-live="polite">
      {#each cards as c, i (i)}<li><b class="card" class:down={!up}>{#if up}{c.card}{:else}<span class="heard">{w.faceDown}</span>{/if}</b><small>{w.looked(c.question)}</small></li>{/each}
      <li><b class="card mine" class:up={mine}>{mine || ''}</b><small>{mine ? w.yourCard : w.youMay}</small></li>
    </ul>
  {:else}<p class="soft">{sheet.card.guessed ? w.noVote(sheet.card, sheet.voices) : w.notVoted}</p>{/if}
  <div class="row" role="group" aria-labelledby="ticket-size" bind:this={what}>
    {#if asks}
      {#each w.cards as p (p)}<Button label={w.points(p)} busy={sends === p} disabled={!!sends && sends !== p} onclick={() => (cards.length && !up ? turns(p) : says(p))}>{p}</Button>{/each}
      {#if cards.length && !up}<Button quiet onclick={() => turns(0)}>{w.turnOver}</Button>{/if}
    {:else}
      {#if poker.points}<Button full busy={sends === poker.points} disabled={!!sends} onclick={() => says(poker.points)}>{w.agree(poker.points)}</Button>{/if}
      {#if mine && mine !== poker.points}<Button full={!poker.points} busy={sends === mine} disabled={!!sends} onclick={() => says(mine)}>{w.takeMine(mine)}</Button>{/if}
      <Button quiet disabled={!!sends} onclick={again}>{w.onceMore}</Button>
    {/if}
  </div>
  {#if asks}<p class="soft">{w.sizeWhy}</p>{/if}
  {#if up}<Said {poker} />{/if}
</section>

<style>
  h3 { margin: var(--s4) 0 var(--s2); }
  .soft { color: var(--soft); font-size: var(--small); }
  .cards { display: flex; flex-wrap: wrap; gap: var(--s3); margin: 0 0 var(--s4); padding: 0; list-style: none; }
  .cards li { display: grid; justify-items: center; align-content: start; gap: var(--s1); width: 104px; text-align: center; }
  .card { display: grid; place-items: center; width: 72px; height: 96px; border: var(--size-stroke) solid var(--ink); border-radius: var(--round); font-size: 1.75rem; font-weight: var(--w-head); font-variant-numeric: tabular-nums; }
  .down { border-color: var(--sun); background: repeating-linear-gradient(45deg, var(--sun) 0 6px, color-mix(in srgb, var(--sun) 72%, var(--ground)) 6px 12px); }
  .mine { border: 2px dashed var(--edge); }
  .mine.up { border: var(--size-stroke) solid var(--sun); background: var(--tint); }
  small { color: var(--soft); font-size: var(--small); line-height: 1.25; }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); margin-bottom: var(--s2); }
  @media (prefers-reduced-motion: no-preference) { .card:not(.down, .mine), .mine.up { animation: turns 0.25s ease-out; } @keyframes turns { from { transform: rotateY(90deg); } } }
  @media (max-width: 480px) { .cards { gap: var(--s2); } .cards li { width: 88px; } }
</style>
