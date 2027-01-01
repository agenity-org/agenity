<!--
  Page: one page of Agenity (docs/adr/0064, 0074). Its name, its tabs, its choices and its main button share one row, and what the page is for begins
  right below it. The page scrolls, and who goes back finds it as far down as they left it. A `Side` that is its last child stands beside the rest
  where there is room. Where the row has no room for the tabs, as on a phone, they have a second one that slides.

    title     its name
    says      a few words on how it stands now: "13 of 39 points left". Never what the page is for
    tabs      [{ id, label, href, count? }], and tab: the one that is shown. One tab alone is none
    actions   at the end of the row: the choices of the page, and the one main thing to do here, `Button sun`
    strip     below the head, above all else: what waits for this person
    wide      it takes all of the width: a board, a map
    fits      what it holds takes the height that is left and scrolls by itself
    flush     with fits: what it holds reaches to its edges, and a line stands below the head
    narrow    it is read or filled in: no line is longer than that is good for
    name      a snippet in place of the title, where more can be done with it than read it
-->
<script>
  import { stays } from '../lib/here.svelte.js';
  import Tabs from './Tabs.svelte';
  let { title, says = '', tabs = [], tab = '', actions, strip, wide = false, fits = false, flush = false, narrow = false, name, children, ...rest } = $props();
  const key = $derived(`page ${title} ${tab}`);
</script>

<div class="page" class:wide class:fits class:flush class:narrow {@attach stays(key)} {...rest}>
  <div class="in">
    <header>
      <h1 class:named={name}>{#if name}{@render name()}{:else}{title}{/if}</h1>
      {#if says}<p class="says">{says}</p>{/if}
      {#if tabs.length > 1}<div class="line"><Tabs label={title} {tabs} value={tab} /></div>{/if}
      {#if actions}<div class="actions">{@render actions()}</div>{/if}
    </header>
    {@render strip?.()}
    <div class="body">{@render children?.()}</div>
  </div>
</div>

<style>
  .page { container: page / inline-size; flex: 1; min-width: 0; min-height: 0; overflow-y: auto; }
  .in { box-sizing: border-box; display: grid; grid-template-columns: minmax(0, 1fr); align-content: start; gap: var(--s4); max-width: calc(var(--size-page) + 2 * var(--side, var(--size-side))); min-height: 100%; margin-inline: auto; padding: var(--s4) var(--side, var(--size-side)) var(--s6); }
  .wide > .in { max-width: none; }
  .narrow > .in { max-width: calc(860px + 2 * var(--side, var(--size-side))); }
  .fits { overflow: clip; }
  .fits > .in { height: 100%; grid-template-rows: auto minmax(0, 1fr); padding-block-end: 0; }
  .flush > .in { gap: 0; padding: 0; }
  .flush > .in > header { padding: var(--s3) var(--side, var(--size-side)); border-block-end: 1px solid var(--line); }
  .flush > .in > .body { grid-row: 2; }
  header { --size-tap: var(--size-hand); display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s4); min-height: var(--size-hand); }
  h1 { display: grid; align-content: center; min-width: 0; min-height: var(--size-hand); font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); overflow-wrap: anywhere; }
  .named { flex: 1 1 0; } /* a long one is cut short, the main button stays beside it */
  .says { color: var(--soft); font-size: var(--small); }
  .actions { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--s2); margin-inline-start: auto; }
  .line { flex: 1 1 100%; order: 1; min-width: 0; } /* the tabs are as wide as their words, on a line of their own */
  .body { min-width: 0; min-height: 0; }
  @media (pointer: fine) and (min-width: 720px) { header { --size-tab: calc(var(--size-mouse) - 6px); } }
  @container page (min-width: 760px) {
    header { flex-wrap: nowrap; }
    h1:has(~ .line) { flex: none; max-width: 24rem; }
    .says { flex: none; }
    .line { flex: 0 1 auto; order: 0; }
    .actions { flex: none; flex-wrap: nowrap; }
  }
  @media (min-width: 1100px) {
    .body:has(> :global(.side)) { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, var(--size-beside)); grid-template-rows: repeat(39, auto) 1fr; align-items: start; column-gap: var(--s5); } /* the last row takes what the side is longer: nothing else moves */
    .body:has(> :global(.side)) > :global(:not(.side)) { grid-column: 1; }
  }
  @media (max-width: 719px) { .in { gap: var(--s3); padding-block-start: var(--s3); } .flush > .in { gap: 0; padding-block-start: 0; } .flush > .in > header { padding-block: var(--s2); } }
</style>
