<!--
  Menu: what can be done with one thing. It stands where it was asked for and never outside of the page; on a phone it comes
  from below. The arrow keys, Home, End and the first letter go through it, Escape and a tap beside it close it, and the
  keyboard goes back to where it was.

    label     of what: "ann"
    items     [{ label, more?, icon?, face?, danger?, disabled?, checked?, onpick }], and null for a line between two groups
    face      a snippet for the sign before an item that has a face: (item.face)
    at        { x, y } where it was asked for
    onclose
    children  more, below the items
-->
<script>
  import { onMount } from 'svelte';
  import Icon from '../components/Icon.svelte';
  import { over } from './over.svelte.js';

  let { label, items = [], face, at = null, onclose = () => {}, children, ...rest } = $props();
  let menu = $state(), size = $state({ w: 0, h: 0 });
  const here = () => [...menu.querySelectorAll('[role^=menuitem]:not(:disabled)')];
  let gone = false; // it closes because whoever showed it takes it away

  onMount(() => {
    const away = over(menu, false);
    size = { w: menu.offsetWidth, h: menu.offsetHeight };
    here()[0]?.focus({ preventScroll: true });
    return () => { gone = true; away(); };
  });
  function pick(e, item) { e.stopPropagation(); onclose(); item.onpick?.(); }
  function onkeydown(e) {
    if (/^(INPUT|TEXTAREA)$/.test(e.target.tagName)) return;
    const all = here(), i = all.indexOf(document.activeElement);
    const to = { ArrowDown: i + 1, ArrowUp: i - 1, Home: 0, End: all.length - 1 }[e.key];
    if (to !== undefined) { e.preventDefault(); all[(to + all.length) % all.length]?.focus(); return; }
    if (e.key === 'Tab') { e.preventDefault(); onclose(); return; }
    if (e.key === 'Escape') { e.stopPropagation(); return; } // the dialog says cancel
    if (e.key.length === 1 && e.key !== ' ' && !e.ctrlKey && !e.metaKey) {
      const next = [...all.slice(i + 1), ...all.slice(0, i + 1)].find((b) => b.textContent.trim().toLowerCase().startsWith(e.key.toLowerCase()));
      if (next) { e.preventDefault(); next.focus(); }
    }
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_to_interactive_role -->
<dialog
  bind:this={menu} class="menu" class:placed={!!at} role="menu" aria-label={label} style:--x="{at?.x ?? 0}px" style:--y="{at?.y ?? 0}px" style:--w="{size.w}px" style:--h="{size.h}px"
  oncancel={(e) => { e.preventDefault(); onclose(); }} onclose={() => { if (!gone) onclose(); }} onclick={(e) => { e.stopPropagation(); if (e.target === menu) onclose(); }}
  oncontextmenu={(e) => { if (e.target === menu) { e.preventDefault(); onclose(); } }} {onkeydown} {...rest}
>
  {#each items as item, i (i)}
    {#if !item}<hr />
    {:else}
      <button type="button" role={item.checked === undefined ? 'menuitem' : 'menuitemcheckbox'} aria-checked={item.checked} class:danger={item.danger} disabled={item.disabled} tabindex="-1" onclick={(e) => pick(e, item)}>
        {#if item.icon}<Icon name={item.icon} size={20} />{:else if item.face}{@render face?.(item.face)}{/if}<span>{item.label}{#if item.more}<small>{item.more}</small>{/if}</span>{#if item.checked}<Icon name="check" size={18} />{/if}
      </button>
    {/if}
  {/each}
  {@render children?.()}
</dialog>

<style>
  .menu { width: max-content; min-width: 13rem; max-width: min(20rem, calc(100vw - 16px)); max-height: min(80dvh, 44rem); padding: var(--s1); border: 1px solid var(--line); border-radius: var(--round); box-shadow: 0 10px 34px rgb(0 0 0 / 0.18); background: var(--ground); color: var(--ink); overflow-y: auto; }
  .menu::backdrop { background: transparent; }
  .placed { margin: 0; inset: clamp(8px, var(--y), max(8px, 100dvh - var(--h) - max(8px, var(--in-bottom)))) auto auto clamp(8px, var(--x), max(8px, 100vw - var(--w) - max(8px, var(--in-right)))); }
  button { display: flex; align-items: center; gap: var(--s3); width: 100%; min-height: var(--size-tap); padding: var(--s1) var(--s3); border: 0; border-radius: var(--round-s); background: none; text-align: start; cursor: pointer; overflow-wrap: anywhere; }
  button span { flex: 1; min-width: 0; }
  small { display: block; font-size: var(--small); opacity: 0.75; }
  button:focus-visible { background: var(--ink); color: var(--ground); outline: 0; }
  @media (hover: hover) { button:hover:not(:disabled) { background: var(--tint); } }
  .danger { color: var(--red); font-weight: var(--w-strong); }
  .danger:focus-visible { color: var(--ground); }
  button:disabled { color: var(--soft); cursor: not-allowed; }
  hr { height: 1px; margin: var(--s1) 0; border: 0; background: var(--line); }
  @media (max-width: 759px) {
    .menu { inset: auto 0 0; width: 100%; max-width: 100%; margin: 0; padding-bottom: max(var(--s2), var(--in-bottom)); border-width: 1px 0 0; border-end-start-radius: 0; border-end-end-radius: 0; }
    .menu::backdrop { background: rgb(0 0 0 / 0.55); }
  }
</style>
