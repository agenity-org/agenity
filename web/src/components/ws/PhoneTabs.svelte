<!--
  PhoneTabs — a phone shows one pane at a time in full height; these are the
  tabs to go from one to the other. Next to the panes of the desktop stand the
  agents that have none, so that every agent is one tap away.
-->
<script>
  import * as T from './layoutWs.js';
  import Face from '../chat/Face.svelte';
  import { chatOf } from '../../lib/chats.svelte.js';

  let {
    layout = null,
    activeLeafId = '',
    roster = [],               // the agents that run
    onpane = () => {},         // (leafId)
    onagent = () => {},        // (name): one that has no pane yet
  } = $props();

  let strip = $state(null);

  let tabs = $derived.by(() => {
    const all = T.leaves(layout).map((l) => {
      const name = l.widget === 'terminal' ? l.config?.agent || '' : '';
      const meta = T.paneMeta(l.widget);
      return { key: l.id, leaf: l.id, terminal: l.widget === 'terminal', name,
        label: name || meta.label };
    });
    const last = all.map((t) => t.terminal).lastIndexOf(true);
    if (last < 0) return all;
    const others = roster.filter((n) => !all.some((t) => t.name === n))
      .map((n) => ({ key: 'agent ' + n, leaf: '', terminal: true, name: n, label: n }));
    return [...all.slice(0, last + 1), ...others, ...all.slice(last + 1)];
  });

  // The tab of the pane on the screen is always in sight.
  $effect(() => {
    activeLeafId;
    strip?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  });
</script>

{#if tabs.length > 1}
<div class="phone-tabs" role="tablist" aria-label="Panes" bind:this={strip} data-testid="phone-tabs">
  {#each tabs as t (t.key)}
    {@const on = !!t.leaf && t.leaf === activeLeafId}
    <button class="ptab" class:on role="tab" aria-selected={on} onclick={() => (t.leaf ? onpane(t.leaf) : onagent(t.name))}>
      {#if t.name}<Face chat={chatOf(t.name) || { name: t.name }} size={22} />{/if}
      <span class="plabel">{t.label}</span>
    </button>
  {/each}
</div>
{/if}

<style>
  .phone-tabs { flex: 0 0 auto; display: flex; gap: 0.25rem; overflow-x: auto; padding: 0.25rem 0.35rem; scrollbar-width: none; background: var(--calm-surface); border-bottom: 1px solid var(--calm-border); }
  .phone-tabs::-webkit-scrollbar { display: none; }
  .ptab { flex: 0 0 auto; display: inline-flex; align-items: center; gap: 0.35rem; min-width: 44px; max-width: 45vw; height: 44px; padding: 0 0.7rem; border: 0; border-radius: 10px; background: transparent; color: var(--calm-fg-muted); font: inherit; font-size: 0.85rem; cursor: pointer; }
  .ptab.on { background: color-mix(in srgb, var(--calm-accent) 14%, transparent); color: var(--calm-fg); font-weight: 600; }
  .plabel { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
</style>
