<!--
  PhoneTabs — a phone shows one pane at a time in full height, and so does each
  place on a larger screen that has no room for all of its panes; these are the
  tabs to go from one to the other. Next to the panes of the desktop stand the
  agents that have none, so that every agent is one tap away. With the keyboard
  they are one stop, and the arrows go from one to the next.
-->
<script>
  import { tick } from 'svelte';
  import * as T from './layoutWs.js';
  import { w } from '../../words/index.js';
  import Face from '../chat/Face.svelte';
  import { calledOf, chatOf } from '../../lib/chats.svelte.js';

  let {
    leaves = [],
    activeLeafId = '',
    others = [],               // the agents that have none
    onpane = () => {},         // (leafId)
    onagent = () => {},        // (name): one that has no pane yet
  } = $props();

  let strip = $state(null);

  let tabs = $derived.by(() => {
    const all = leaves.map((l) => {
      const name = l.widget === 'terminal' ? l.config?.agent || '' : '';
      const meta = T.paneMeta(l.widget);
      return { key: l.id, leaf: l.id, terminal: l.widget === 'terminal', name,
        label: name ? calledOf(name, true) : meta.label };
    });
    const last = all.map((t) => t.terminal).lastIndexOf(true);
    if (last < 0) return all;
    const more = others.map((n) => ({ key: 'agent ' + n, leaf: '', terminal: true, name: n, label: calledOf(n, true) }));
    return [...all.slice(0, last + 1), ...more, ...all.slice(last + 1)];
  });
  const isOn = (t) => !!t.leaf && t.leaf === activeLeafId;

  function choose(t) {
    if (t.leaf) { onpane(t.leaf); return; }
    onagent(t.name); // it takes the place of another one, whose tab goes with it
    tick().then(() => { if (document.activeElement === document.body) strip?.querySelector('[aria-selected="true"]')?.focus(); });
  }
  function onkeydown(e) {
    const all = [...strip.children], at = all.indexOf(e.target), ahead = getComputedStyle(strip).direction === 'rtl' ? -1 : 1;
    const to = { ArrowRight: at + ahead, ArrowLeft: at - ahead, Home: 0, End: all.length - 1 }[e.key];
    if (to === undefined || at < 0 || e.ctrlKey || e.altKey || e.metaKey) return;
    e.preventDefault();
    all[(to + all.length) % all.length].focus();
  }

  // The tab of the pane on the screen is always in sight.
  $effect(() => {
    activeLeafId;
    strip?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  });
</script>

{#if tabs.length > 1}
<div class="phone-tabs" role="tablist" tabindex="-1" aria-label={w.agent.panes} bind:this={strip} {onkeydown} data-testid="phone-tabs">
  {#each tabs as t (t.key)}
    {@const on = isOn(t)}
    <button class="ptab" class:on role="tab" aria-selected={on} tabindex={on || (t === tabs[0] && !tabs.some(isOn)) ? 0 : -1} onclick={() => choose(t)}>
      {#if t.name}<Face chat={chatOf(t.name) || { name: t.name }} size={22} />{/if}
      <span class="plabel">{t.label}</span>
    </button>
  {/each}
</div>
{/if}

<style>
  .phone-tabs { flex: 0 0 auto; display: flex; gap: var(--s1); overflow-x: auto; padding: 0 var(--s2); scrollbar-width: none; border-bottom: 1px solid var(--line); }
  .phone-tabs::-webkit-scrollbar { display: none; }
  .ptab { flex: 0 0 auto; display: inline-flex; align-items: center; gap: var(--s2); min-width: var(--size-tap); max-width: 45vw; height: 48px; padding: 0 var(--s3); border: 0; border-bottom: 4px solid transparent; background: none; color: var(--soft); cursor: pointer; }
  .ptab.on { border-color: var(--ink); color: var(--ink); font-weight: var(--w-strong); }
  .ptab:focus-visible { outline-offset: -4px; }
  .plabel { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
</style>
