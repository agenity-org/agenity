<!--
  WsRail: the way around. On a computer it is the bar at the left: new work, the views, and the
  settings at its foot. Above the line stands what a person looks at every day, below it what the
  agents do in detail. On a phone the first five views and the menu are a bar at the bottom.

  A view is a saved arrangement of panes (layoutWs.js). A double click or a right click renames
  one, dragging moves it, Ctrl+1 to 9 opens it. The page owns the list and all that changes it.
-->
<script module>
  // On a phone so many views have a place of their own. The others are in the menu.
  export const ON_PHONE = 5;
</script>

<script>
  import Icon from '../Icon.svelte';
  import * as T from './layoutWs.js';

  let {
    workspaces = [],
    news = {},                 // how many questions wait for the person, at the view that shows them, by its ID
    fresh = {},                // the views in which there is something to read, by their IDs
    activeId = '',
    renamingId = '',
    renameVal = $bindable(''),
    phone = false,
    small = false,             // only the signs
    canGrow = true,            // there is room for the words
    menuOpen = false,
    menu = null,               // what the menu holds
    onselect = () => {},
    onadd = () => {},
    onnew = () => {},
    onsettings = () => {},
    onmenu = () => {},
    onsmall = () => {},
    onstartrename = () => {},
    oncommitrename = () => {},
    oncancelrename = () => {},
    onreorder = () => {},      // (fromIndex, toIndex)
    onctxmenu = () => {},      // (view, clientX, clientY),
    bare = false, // while it is set up for the first time: no views yet
  } = $props();

  const daily = $derived(workspaces.filter((w) => !T.behind(w)));
  const behind = $derived(workspaces.filter(T.behind));
  const inBar = $derived([...daily, ...behind].slice(0, ON_PHONE));

  let dragId = $state('');
  function autofocus(node) { node.focus(); node.select(); }
  function onDrop(e, to) {
    e.preventDefault();
    const at = (id) => workspaces.findIndex((w) => w.id === id);
    if (dragId && dragId !== to.id) onreorder(at(dragId), at(to.id));
    dragId = '';
  }
  function arrows(e) {
    const step = { ArrowDown: 1, ArrowRight: 1, ArrowUp: -1, ArrowLeft: -1 }[e.key];
    if (!step || renamingId) return;
    const all = [...e.currentTarget.querySelectorAll('[role="tab"]')], at = all.indexOf(document.activeElement);
    if (at >= 0) { e.preventDefault(); all[(at + step + all.length) % all.length].focus(); }
  }
  const shortcut = (w) => { const at = workspaces.indexOf(w); return at < 9 ? ` (Ctrl+${at + 1})` : ''; };
</script>

{#snippet tab(w)}
  <div
    class="item" class:on={activeId === w.id} class:dragged={dragId === w.id}
    role="tab" aria-selected={activeId === w.id} tabindex={activeId === w.id ? 0 : -1}
    title={small || phone ? w.name : `${w.name}${shortcut(w)}`}
    draggable={!phone && renamingId !== w.id}
    onclick={() => onselect(w.id)}
    onkeydown={(e) => { if (e.target === e.currentTarget && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); onselect(w.id); } }}
    ondblclick={() => onstartrename(w.id)}
    oncontextmenu={(e) => { e.preventDefault(); onctxmenu(w, e.clientX, e.clientY); }}
    ondragstart={(e) => { dragId = w.id; e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', w.id); }}
    ondragover={(e) => e.preventDefault()}
    ondrop={(e) => onDrop(e, w)}
    ondragend={() => (dragId = '')}
  >
    <Icon name={T.kindOf(w)} size={phone ? 22 : 18} />
    {#if renamingId === w.id}
      <input
        bind:value={renameVal} aria-label="Name of the view" use:autofocus
        onclick={(e) => e.stopPropagation()}
        onkeydown={(e) => { if (e.key === 'Enter') oncommitrename(); if (e.key === 'Escape') oncancelrename(); }}
        onblur={oncommitrename}
      />
    {:else}
      <span class="word">{w.name}</span>
      {#if news[w.id]}<b class="news" aria-label={news[w.id] === 1 ? '1 question waits for you' : `${news[w.id]} questions wait for you`}>{news[w.id] > 99 ? '99+' : news[w.id]}</b>
      {:else if fresh[w.id]}<i class="fresh" role="img" aria-label="Something new"></i>{/if}
    {/if}
  </div>
{/snippet}

{#if phone}
  <nav class="bar" aria-label="Agenity">
    <div class="tabs" role="tablist" tabindex="-1" aria-label="Views" hidden={bare} onkeydown={arrows}>{#each inBar as w (w.id)}{@render tab(w)}{/each}</div>
    <button class="item" class:on={!inBar.some((w) => w.id === activeId)} type="button" aria-haspopup="menu" aria-expanded={menuOpen} onclick={onmenu}><Icon name="more" size={22} /><span class="word">Menu</span></button>
    {#if menuOpen}{@render menu?.(workspaces.filter((w) => !inBar.includes(w)))}{/if}
  </nav>
{:else}
  <nav class="rail" class:small aria-label="Agenity">
    <div class="head">
      {#if !small}<span class="brand"><span class="mark"><Icon name="wave" size={15} /></span>Agenity</span>{/if}
      {#if canGrow}<button class="sign" type="button" aria-label={small ? 'Show the names' : 'Only the signs'} title={small ? 'Show the names' : 'Only the signs'} onclick={onsmall}><Icon name="side" /></button>
      {:else}<span class="mark"><Icon name="wave" size={15} /></span>{/if}
    </div>
    <button class="new" type="button" hidden={bare} title="Tell a lead what you want to get done" onclick={onnew}><Icon name="plus" /><span class="word">New work</span></button>
    <div class="tabs" role="tablist" tabindex="-1" aria-label="Views" aria-orientation="vertical" hidden={bare} onkeydown={arrows}>
      {#each daily as w (w.id)}{@render tab(w)}{/each}
      {#if daily.length && behind.length}<hr />{/if}
      {#each behind as w (w.id)}{@render tab(w)}{/each}
    </div>
    <button class="item add" type="button" hidden={bare} title="Add a view of your own" onclick={onadd}><Icon name="plus" size={15} /><span class="word">Add a view</span></button>
    <div class="foot">
      <button class="item" type="button" title="Settings" onclick={onsettings}><Icon name="settings" /><span class="word">Settings</span></button>
      <button class="sign" type="button" aria-label="Menu" title="Menu" aria-haspopup="menu" aria-expanded={menuOpen} onclick={onmenu}><Icon name="more" /></button>
      {#if menuOpen}{@render menu?.([])}{/if}
    </div>
  </nav>
{/if}

<style>
  .rail { flex: 0 0 auto; width: 13rem; box-sizing: border-box; display: flex; flex-direction: column; gap: 0.15rem; padding: 0.75rem 0.6rem 0.6rem; background: var(--calm-surface-2); border-right: 1px solid var(--calm-border); z-index: 30; }
  .head { display: flex; align-items: center; justify-content: space-between; min-height: 32px; padding: 0 0.1rem 0 0.35rem; margin-bottom: 0.45rem; }
  .rail .brand { color: var(--calm-fg); display: inline-flex; align-items: center; gap: 0.55rem; font-weight: 700; font-size: 1.02rem; letter-spacing: -0.015em; }
  .mark { display: inline-grid; place-items: center; width: 26px; height: 26px; border-radius: 8px; color: var(--calm-on-primary); background: var(--calm-primary); }
  .new { display: flex; align-items: center; justify-content: center; gap: 0.45rem; min-height: 38px; margin-bottom: 0.6rem; border: 0; border-radius: 10px; color: var(--calm-on-primary); background: var(--calm-primary); font: inherit; font-size: 0.88rem; font-weight: 600; cursor: pointer; }
  .new:hover { filter: brightness(1.07); }
  .tabs { display: flex; flex-direction: column; gap: 0.15rem; min-height: 0; overflow-y: auto; outline: none; }
  hr { width: calc(100% - 1rem); height: 1px; margin: 0.45rem 0.5rem; border: 0; flex: 0 0 auto; background: var(--calm-border); }
  .item { flex: 0 0 auto; box-sizing: border-box; display: flex; align-items: center; gap: 0.65rem; width: 100%; min-height: 36px; padding: 0 0.65rem; border: 0; border-radius: 9px; background: transparent; color: var(--calm-fg-muted); font: inherit; font-size: 0.88rem; font-weight: 500; text-align: left; cursor: pointer; user-select: none; }
  .item:hover { background: var(--calm-chip-hover); color: var(--calm-fg); }
  .item.on { background: color-mix(in srgb, var(--calm-accent) 14%, transparent); color: var(--calm-fg); font-weight: 600; }
  .item.on :global(.icon) { color: var(--calm-accent); }
  .item.dragged { opacity: 0.5; }
  .word { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .new .word { flex: 0 0 auto; }
  .item input { flex: 1; min-width: 0; box-sizing: border-box; padding: 0.1rem 0.3rem; border: 1px solid var(--calm-accent); border-radius: 6px; background: var(--calm-input); color: var(--calm-fg); font: inherit; }
  .news { min-width: 19px; box-sizing: border-box; padding: 0 0.35rem; border-radius: 10px; font-size: 0.7rem; font-weight: 700; line-height: 19px; text-align: center; color: var(--calm-on-primary); background: var(--calm-danger); }
  .fresh { flex: 0 0 auto; width: 8px; height: 8px; margin-right: 0.35rem; border-radius: 50%; background: var(--calm-accent); }
  .add { font-size: 0.8rem; min-height: 32px; }
  .foot { position: relative; display: flex; align-items: center; gap: 0.15rem; margin-top: auto; padding-top: 0.5rem; }
  .foot .item { flex: 1; width: auto; min-width: 0; }
  .sign { flex: 0 0 auto; display: inline-grid; place-items: center; width: 34px; height: 34px; padding: 0; border: 0; border-radius: 9px; background: transparent; color: var(--calm-fg-muted); cursor: pointer; }
  .sign:hover, .sign[aria-expanded='true'] { background: var(--calm-chip-hover); color: var(--calm-fg); }
  .item:focus-visible, .sign:focus-visible, .new:focus-visible { outline: 2px solid var(--calm-accent); outline-offset: 1px; }

  .rail > [hidden], .bar > [hidden] { display: none; }

  .small { width: 60px; }
  .small .head, .small .foot { justify-content: center; padding-left: 0; padding-right: 0; flex-direction: column; }
  .small .foot .item { flex: 0 0 auto; width: 100%; }
  .small .item, .small .new { justify-content: center; padding: 0; position: relative; }
  .small .word { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  .small .news { position: absolute; top: 2px; right: 0; min-width: 16px; padding: 0 0.25rem; font-size: 0.62rem; line-height: 16px; }

  .small .fresh { position: absolute; top: 6px; right: 6px; margin: 0; }

  .bar { position: relative; flex: 0 0 auto; display: flex; padding: 0.2rem 0.25rem calc(0.2rem + env(safe-area-inset-bottom)); background: var(--calm-surface); border-top: 1px solid var(--calm-border); z-index: 30; }
  .bar .tabs { flex: 4; flex-direction: row; gap: 0; overflow: visible; }
  .bar .item { flex: 1 1 0; min-width: 0; min-height: 50px; flex-direction: column; justify-content: center; gap: 0.2rem; padding: 0 0.1rem; position: relative; font-size: 0.68rem; }
  .bar .item.on { background: transparent; color: var(--calm-accent-text); }
  .bar .word { flex: 0 0 auto; max-width: 100%; }
  .bar .news { position: absolute; top: 1px; left: calc(50% + 5px); }
  .bar .fresh { position: absolute; top: 5px; left: calc(50% + 9px); margin: 0; }
</style>
