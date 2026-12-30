<!--
  WsItself: Agenity itself among the agents, above their teams, for it belongs to none. It says on what it runs,
  whether it works and how much of its subscription is used. A click shows its terminal, as with every agent.
  onpick(name)          the person wants to see it
  onmenu(name, x, y)    or what can be done with it
-->
<script>
  import Face from '../chat/Face.svelte';
  import Icon from '../Icon.svelte';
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
  <div class="itself" class:selected role="button" tabindex="0" data-testid="agent-itself"
    onclick={(e) => { e.stopPropagation(); onpick(ITSELF); }}
    onkeydown={(e) => { if (e.target === e.currentTarget && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); onpick(ITSELF); } }}
    oncontextmenu={(e) => { e.preventDefault(); e.stopPropagation(); onmenu(ITSELF, e.clientX, e.clientY); }}>
    <span class="face"><Face chat={is} size={32} /><span class="dot {is.state || 'ready'}"></span></span>
    <span class="is">
      <b>{ITSELF}</b>
      <span>{onWhat(is)}</span>
      <span class:off={is.state === 'off'}>{nowOf(is)}</span>
    </span>
    <button class="more" type="button" title="More" aria-label={`More for ${ITSELF}`} aria-haspopup="menu" onclick={menuAt}><Icon name="more" size={16} /></button>
  </div>
{/if}

<style>
  .itself { flex: 0 0 auto; box-sizing: border-box; display: flex; align-items: center; gap: 0.65rem; width: 100%; min-height: 44px; padding: 0.42rem 0.5rem; color: var(--calm-fg); border-radius: 10px; cursor: pointer; transition: background 0.13s ease; }
  .itself:hover { background: var(--calm-chip-hover); }
  .itself.selected { background: color-mix(in srgb, var(--calm-accent) 14%, transparent); }
  .itself:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; }
  .face { position: relative; flex: 0 0 auto; display: inline-flex; }
  .dot { position: absolute; right: -2px; bottom: -2px; width: 9px; height: 9px; border-radius: 50%; border: 2px solid var(--calm-surface); background: var(--calm-ok); }
  .dot.works { animation: works 1.2s ease-in-out infinite alternate; }
  .dot.starts { background: var(--calm-fg-faint); }
  .dot.off { background: var(--calm-warn); }
  @keyframes works { to { transform: scale(1.45); } }
  @media (prefers-reduced-motion: reduce) { .dot.works { animation: none; } }
  .is { min-width: 0; flex: 1; display: flex; flex-direction: column; font-size: 0.74rem; line-height: 1.35; }
  .is b { font-size: 0.86rem; }
  .is span { color: var(--calm-fg-muted); overflow-wrap: anywhere; }
  .is .off { color: var(--calm-warn-text); }
  .more { flex: 0 0 auto; width: 28px; height: 28px; display: inline-flex; align-items: center; justify-content: center; padding: 0; background: transparent; border: 0; border-radius: 6px; color: var(--calm-fg-muted); cursor: pointer; }
  .more:hover { background: var(--calm-chip); color: var(--calm-accent); }
  .more:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 1px; }
  @media (max-width: 719px) { .more { width: 44px; height: 44px; } }
</style>
