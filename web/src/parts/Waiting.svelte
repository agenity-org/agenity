<!--
  Waiting: the answer is on its way. An answer within 300 ms needs no word, so nothing flickers. After that it says what is
  looked up, and after five seconds that this is longer than usual. While there is
  no line, which is said once above the page, it says that it comes by itself. It holds the place of so many rows, so that the page
  does not jump when they come.

    what    "the board"
    rows    how many
-->
<script>
  import { onMount } from 'svelte';
  import { line } from '../lib/line.svelte.js';
  import { w } from '../words/index.js';
  let { what, rows = 3 } = $props();
  let since = $state(0); // 0 at once, 1 one sees it, 2 it is long
  onMount(() => {
    const a = setTimeout(() => (since = 1), 300), b = setTimeout(() => (since = 2), 5000);
    return () => { clearTimeout(a); clearTimeout(b); };
  });
</script>

<div class="waiting" data-since={since}>
  <p role="status">{#if line.cut}{w.parts.comes}{:else if since}{w.parts.loading(what)} {#if since > 1}{w.parts.slow}{/if}{/if}</p>
  <div aria-hidden="true">{#each { length: rows } as _, i (i)}<i style:--at={i} class:still={line.cut}></i>{/each}</div>
</div>

<style>
  .waiting[data-since='0'] { visibility: hidden; }
  p { min-height: 1.45em; margin-bottom: var(--s2); color: var(--soft); }
  i { display: block; height: 44px; margin-bottom: var(--s2); background: var(--tint); animation: breathe 1.4s ease-in-out calc(var(--at) * 0.12s) infinite alternate; }
  .still { animation: none; }
  @keyframes breathe { to { background: var(--line); } }
</style>
