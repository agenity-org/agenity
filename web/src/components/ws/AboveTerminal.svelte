<!--
  AboveTerminal: the line above a terminal. On what somebody runs, what it does now, and the button that changes the first.
  Agenity itself has it (WsItselfWork) and every other agent (WsAgentWork).
  what     its program, its model and whose that is
  now      what it does, or where a change stands
  off      it cannot work
  change   the words on the button; without them there is none
-->
<script>
  let { what = '', now = '', off = false, change = '', onchange } = $props();
</script>

<div class="on" data-testid="runs-on">
  <p>{#if what}<b>{what}</b>{/if} <span class:off role="status">{now}</span></p>
  {#if change}<button type="button" onclick={onchange}>{change}</button>{/if}
</div>

<style>
  .on { flex: 0 0 auto; display: flex; align-items: center; gap: 0.6rem; padding: 0.4rem 0.6rem; border-bottom: 1px solid var(--calm-border); }
  p { flex: 1; min-width: 0; margin: 0; font-size: 0.78rem; line-height: 1.4; overflow-wrap: anywhere; }
  b { display: block; font-weight: 600; }
  span { color: var(--calm-fg-muted); }
  .off { color: var(--calm-warn-text); }
  button { flex: 0 0 auto; padding: 0.4rem 0.75rem; background: var(--calm-chip); color: var(--calm-fg); border: 1px solid var(--calm-border); border-radius: 8px; font: inherit; font-size: 0.8rem; cursor: pointer; }
  button:hover { background: var(--calm-chip-hover); }
  button:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 1px; }
  @media (max-width: 719px) { button { min-height: 44px; } }
</style>
