<!--
  WsItself: Agenity itself among the agents, above their teams, for it belongs to none. It says on what it runs,
  whether it works and how much of its subscription is used. A click shows its terminal, as with every agent.
  onpick(name)          the person wants to see it
  onmenu(name, x, y)    or what can be done with it
-->
<script>
  import Button from '../../parts/Button.svelte';
  import { w } from '../../words/index.js';
  import Face from '../chat/Face.svelte';
  import { ITSELF, nowOf, onWhat, seenItself } from '../../lib/itself.svelte.js';

  let { selected = false, onpick = () => {}, onmenu = () => {} } = $props();
  const is = $derived(seenItself());

  function menuAt(e) {
    e.stopPropagation();
    const r = e.currentTarget.getBoundingClientRect();
    onmenu(ITSELF, r.left, r.bottom);
  }
</script>

{#if is}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="itself" class:selected data-testid="agent-itself" oncontextmenu={(e) => { e.preventDefault(); e.stopPropagation(); onmenu(ITSELF, e.clientX, e.clientY); }}>
    <button type="button" class="body" onclick={(e) => { e.stopPropagation(); onpick(ITSELF); }}>
      <span class="face"><Face chat={is} size={36} /><span class="dot {is.state || 'ready'}"></span></span>
      <span class="is">
        <b>{ITSELF}</b>
        <span>{onWhat(is)}</span>
        <span class:off={is.state === 'off'}>{nowOf(is)}</span>
      </span>
    </button>
    <Button sign="more" label={w.agent.moreFor(ITSELF)} aria-haspopup="menu" onclick={menuAt} />
  </div>
{/if}

<style>
  .itself { flex: 0 0 auto; display: flex; align-items: center; padding-inline-start: var(--s2); }
  @media (hover: hover) { .itself:hover { background: var(--tint); } }
  .selected { background: var(--tint); box-shadow: inset 4px 0 0 var(--ink); }
  .body { flex: 1; min-width: 0; display: flex; align-items: center; gap: var(--s3); min-height: 52px; padding: var(--s2) 0; border: 0; background: none; text-align: start; cursor: pointer; }
  .face { position: relative; flex: 0 0 auto; display: inline-flex; }
  .dot { position: absolute; inset-inline-end: -2px; bottom: -2px; width: 11px; height: 11px; border-radius: 50%; border: 2px solid var(--ground); background: var(--sea); }
  .dot.works { animation: works 1.2s ease-in-out infinite alternate; }
  .dot.starts { background: var(--soft); }
  .dot.off { background: var(--red); }
  @keyframes works { to { transform: scale(1.45); } }
  @media (prefers-reduced-motion: reduce) { .dot.works { animation: none; } }
  .is { min-width: 0; flex: 1; display: grid; font-size: var(--small); line-height: 1.35; }
  .is b { font-size: var(--text); }
  .is span { color: var(--soft); overflow-wrap: anywhere; }
  .is .off { color: var(--red); }
</style>
