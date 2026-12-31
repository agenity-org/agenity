<!--
  Page: one page of Agenity (docs/adr/0064). Its name, the one line that says for what it is there, its tabs and what it holds. The page scrolls,
  and who goes back finds it as far down as they left it. A `Side` that is its last child stands beside the rest where there is room.

    title     its name
    why       one line
    tabs      [{ id, label, href, count? }], and tab: the one that is shown. One tab alone is none
    actions   at the right of the name: the one main thing to do here, `Button sun`
    strip     below the head, above all else: what waits for this person
    wide      it takes all of the width: a board, a map
    fits      what it holds takes the height that is left and scrolls by itself
    narrow    it is read or filled in: no line is longer than that is good for
-->
<script>
  import { stays } from '../lib/here.svelte.js';
  import Tabs from './Tabs.svelte';
  let { title, why = '', tabs = [], tab = '', actions, strip, wide = false, fits = false, narrow = false, children, ...rest } = $props();
  const key = $derived(`page ${title} ${tab}`);
</script>

<div class="page" class:wide class:fits class:narrow {@attach stays(key)} {...rest}>
  <div class="in">
    <header>
      <div class="name"><h1>{title}</h1>{#if why}<p>{why}</p>{/if}</div>
      {#if actions}<div class="actions">{@render actions()}</div>{/if}
      {#if tabs.length > 1}<div class="line"><Tabs label={title} {tabs} value={tab} /></div>{/if}
    </header>
    {@render strip?.()}
    <div class="body">{@render children?.()}</div>
  </div>
</div>

<style>
  .page { flex: 1; min-width: 0; min-height: 0; overflow-y: auto; }
  .in { box-sizing: border-box; display: grid; grid-template-columns: minmax(0, 1fr); align-content: start; gap: var(--s4); max-width: calc(var(--size-page) + 2 * var(--side, var(--size-side))); min-height: 100%; margin-inline: auto; padding: var(--s5) var(--side, var(--size-side)) var(--s6); }
  .wide > .in { max-width: none; }
  .narrow > .in { max-width: calc(860px + 2 * var(--side, var(--size-side))); }
  .fits { overflow: clip; }
  .fits > .in { height: 100%; grid-template-rows: auto minmax(0, 1fr); padding-block-end: 0; }
  header { display: flex; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: var(--s3) var(--s4); }
  .name { flex: 1 1 18rem; min-width: 0; }
  h1 { font-size: var(--head); font-weight: var(--w-head); line-height: var(--l-head); overflow-wrap: anywhere; }
  p { margin-block-start: var(--s1); color: var(--soft); }
  .actions { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); }
  .line { flex: 1 1 100%; min-width: 0; } /* the tabs are as wide as their words, on a line of their own */
  .body { min-width: 0; min-height: 0; }
  @media (min-width: 1100px) {
    .body:has(> :global(.side)) { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, var(--size-beside)); align-items: start; gap: var(--s5); }
    .body:has(> :global(.side)) > :global(:not(.side)) { grid-column: 1; }
  }
  @media (max-width: 719px) { .in { gap: var(--s3); padding-block-start: var(--s4); } .name { flex-basis: 12rem; } }
</style>
