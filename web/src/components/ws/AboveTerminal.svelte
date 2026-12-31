<!--
  AboveTerminal: the line above a terminal. On what somebody runs, what it does now, and the button that changes the first.
  Agenity itself has it (WsItselfWork) and every other agent (WsAgentWork).
  what     its program, its model and whose that is
  now      what it does, or where a change stands
  off      it cannot work
  change   the words on the button; without them there is none
-->
<script>
  import Button from '../../parts/Button.svelte';
  let { what = '', now = '', off = false, change = '', onchange } = $props();
</script>

<div class="on" data-testid="runs-on">
  <p>{#if what}<span class="what">{what}</span>{/if} <span class:off role="status">{now}</span></p>
  {#if change}<Button quiet onclick={onchange}>{change}</Button>{/if}
</div>

<style>
  .on { flex: 0 0 auto; display: flex; align-items: center; gap: var(--s3); min-height: 48px; padding: 2px var(--s3); border-bottom: 1px solid var(--line); }
  .on > :global(.button) { flex: 0 0 auto; font-size: var(--small); }
  p { flex: 1; min-width: 0; font-size: var(--small); line-height: 1.35; overflow-wrap: anywhere; }
  .what { display: block; color: var(--ink); }
  span { color: var(--soft); }
  .off { color: var(--red); }
</style>
