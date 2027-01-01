<!--
  AboveTerminal: the line above a terminal. On what somebody runs, what it does now, and the button that changes the first.
  Agenity itself has it (WsItselfWork) and every other agent (WsAgentWork).
  what     its program, its model and whose that is
  now      what it does, or where a change stands
  off      it cannot work
  change   the words on the button; without them there is none
  begins   a snippet before it: who that is; ends: a snippet after the button. Where there is room all of it is one line
-->
<script>
  import Button from '../../parts/Button.svelte';
  let { what = '', now = '', off = false, change = '', onchange, begins, ends } = $props();
</script>

<div class="on" class:begins data-testid="runs-on">
  {#if begins}<div class="who">{@render begins()}</div>{/if}
  <p>{#if what}<span class="what">{what}</span>{/if} <span class:off role="status">{now}</span></p>
  {#if change}<Button quiet onclick={onchange}>{change}</Button>{/if}
  {@render ends?.()}
</div>

<style>
  .on { flex: 0 0 auto; display: flex; align-items: center; gap: var(--s3); min-height: 48px; padding: 2px var(--s3); border-bottom: 1px solid var(--line); }
  .on > :global(.button) { flex: 0 0 auto; font-size: var(--small); }
  p { flex: 1; min-width: 0; font-size: var(--small); line-height: 1.35; overflow-wrap: anywhere; }
  .what { display: block; color: var(--ink); }
  span { color: var(--soft); }
  .off { color: var(--red); }
  .who { flex: 1 1 0; display: flex; align-items: center; gap: var(--s2); min-width: 0; }
  .begins { padding-inline: var(--side); background: var(--tint); }
  .begins p { flex: 0 1 auto; max-width: 45%; text-align: end; }
  @media (max-width: 719px) {
    .begins { flex-wrap: wrap; row-gap: 0; }
    .begins .who { flex: 1 1 60%; order: -2; }
    .begins > :global(.alone) { order: -1; }
    .begins p { flex: 1 1 45%; max-width: none; text-align: start; }
  }
</style>
