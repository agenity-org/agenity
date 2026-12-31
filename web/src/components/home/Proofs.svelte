<!--
  Proofs: whether tickets of one project work (docs/adr/0052). All that wait for this person are one card, with a line and an answer of its own for
  each. A few are shown, the others with a tap. The card stays as it is while they answer one after the other, so that what they
  write in one line is not gone because another one has arrived.

  Props:
    all     the questions, the oldest first
    who, when, past, onsent   as in Question
    first   they stand under the words of the first one, which are not said again (in the conversation)
-->
<script>
  import { tick } from 'svelte';
  import { onHome } from '../../lib/home.svelte.js';
  import Button from '../../parts/Button.svelte';
  import Card from '../../parts/Card.svelte';
  import { w } from '../../words/index.js';
  import Question from './Question.svelte';

  let { all, who = '', when = '', past = false, first = false, onsent = () => {} } = $props();
  const t = w.home, SOME = 3;
  let whole = $state(false), card = $state();
  const more = $derived(all.length - SOME), hides = $derived(more > 0 && !whole && !all.slice(SOME).some((q) => q.id === onHome.sought));
  async function shows() {
    whole = true;
    await tick();
    card?.querySelectorAll('[data-testid="question"]')[SOME]?.focus({ preventScroll: true }); // the button is gone, and the keyboard goes on there
  }
</script>

<div bind:this={card}>
  <Card ask data-testid="proofs">
    {#if who}<p class="who">{t.of(who, when)}</p>{/if}
    {#if first}<p class="many">{t.alsoLook(all.length)}</p>
    {:else if all.length > 1}<h3 class="many">{t.lookAt(all.length)}</h3>{/if}
    <ul class:several={first || all.length > 1}>
      {#each all as q, i (q.id)}<li hidden={hides && i >= SOME}><Question {q} line={first || all.length > 1 ? 'one of them' : 'alone'} {past} {onsent} /></li>{/each}
    </ul>
    {#if hides}<Button onclick={shows}>{t.lookMore(more)}</Button>{/if}
  </Card>
</div>

<style>
  .who { font-size: var(--small); }
  .many { margin: 2px 0 var(--s1); font-size: 1.1875rem; font-weight: var(--w-head); line-height: 1.25; color: var(--ink); }
  ul { margin: 0; padding: 0; list-style: none; }
  .several li { padding-block: var(--s3); border-top: 1px solid var(--line); }
  .several li:first-child { margin-top: var(--s3); }
  .several li:last-child { padding-bottom: 0; }
</style>
