<!--
  Tabs: the few views of one page. Each is a link with an address of its own, and one of them is lit. On a phone the row slides, and the lit one is
  in sight.

    label   of what: the name of the page
    tabs    [{ id, label, href, count?, title? }]: `count` says how many things are in it, `title` what it means
    value   which one is shown
-->
<script>
  import { say } from '../words/index.js';
  let { label, tabs = [], value = '' } = $props();
  let row = $state();
  const wide = $derived(tabs.map((t) => `${t.label} ${t.count ?? ''}`).join());
  // Another one is lit, a number comes, a phone is turned, something opens beside the page: whatever moves the lit one, it is in sight after that.
  // Who slides the row by hand moves none of them, and it stays where they have put it.
  $effect(() => {
    const lit = wide && value && row?.querySelector('[aria-current]');
    if (!lit) return;
    const moved = new ResizeObserver(() => {
      const a = lit.getBoundingClientRect(), b = row.getBoundingClientRect();
      if (a.left < b.left || a.right > b.right) row.scrollBy({ left: a.left - b.left - (b.width - a.width) / 2 });
    });
    for (const one of [row, ...row.children]) moved.observe(one);
    return () => moved.disconnect();
  });
</script>

<nav class="tabs" aria-label={label} bind:this={row}>
  {#each tabs as t (t.id)}<a href={t.href} title={t.title} aria-current={t.id === value ? 'page' : undefined}>{t.label}{#if t.count !== undefined}<small>{say(t.count)}</small>{/if}</a>{/each}
</nav>

<style>
  .tabs { display: flex; gap: 2px; width: fit-content; max-width: 100%; box-sizing: border-box; padding: 3px; border-radius: var(--round); background: var(--tint); overflow-x: auto; overscroll-behavior-x: contain; scrollbar-width: none; }
  a { flex: 0 0 auto; display: inline-flex; align-items: center; gap: var(--s2); min-height: var(--size-tab, var(--size-tap)); box-sizing: border-box; padding: 0 clamp(var(--s2), 5vw - 9px, var(--s4)); border-radius: calc(var(--round) - 3px); color: var(--soft); font-weight: var(--w-strong); text-decoration: none; white-space: nowrap; }
  @media (hover: hover) { a:hover { color: var(--ink); } }
  [aria-current] { background: var(--ground); color: var(--ink); box-shadow: 0 1px 3px rgb(0 0 0 / 0.18); }
  a:focus-visible { outline-offset: -3px; }
  small { font-size: var(--small); font-weight: var(--w-text); color: var(--soft); }
  @media (forced-colors: active) { [aria-current] { outline: 2px solid; outline-offset: -2px; } }
</style>
