<!--
  Trouble: something could not be done or shown. It says what, why in the words of whoever refused, and offers to try again.
  What the page knew before stays beside it.

    title     what did not work: "The board could not be shown"
    why       the reason
    onagain   reads it again; while its promise runs, the button says so. It changes nothing, so it can be pressed at an earlier moment too
    actions   what else helps
-->
<script>
  import Button from './Button.svelte';
  import { w } from '../words/index.js';
  let { title, why = '', onagain = undefined, actions } = $props();
  let tries = $state(false);
  async function again() { tries = true; try { await onagain(); } finally { tries = false; } }
</script>

<div class="trouble" role="alert">
  <h3>{title}</h3>
  {#if why}<p>{why}</p>{/if}
  {#if onagain || actions}<div>{#if onagain}<Button busy={tries} onclick={again} data-leads>{tries ? w.parts.trying : w.parts.tryAgain}</Button>{/if}{@render actions?.()}</div>{/if}
</div>

<style>
  .trouble { display: grid; justify-items: start; gap: var(--s2); max-width: 36rem; padding: var(--s3) var(--s4); border-inline-start: 6px solid var(--red); background: var(--tint); overflow-wrap: anywhere; }
  p { color: var(--soft); }
  div > div { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s1); }
</style>
