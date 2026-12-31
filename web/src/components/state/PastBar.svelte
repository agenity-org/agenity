<!-- PastBar: the page shows an earlier moment. It says which, that nothing can be changed there, and leads back. -->
<script>
  import Button from '../../parts/Button.svelte';
  import { backToNow, isPast, moves, seen } from '../../lib/moment.svelte.js';
  import { w as words } from '../../words/index.js';
  const w = words.state;
  let says = $state(''), timer;
  async function copy() {
    clearTimeout(timer);
    try { await navigator.clipboard.writeText(location.href); says = w.copied; } catch { says = w.notCopied; }
    timer = setTimeout(() => (says = ''), 4000);
  }
</script>

{#if isPast() && !moves()}
  <section class="past" aria-label={w.past} data-testid="past">
    <p><b>{w.pastBar(seen())}</b> <span>{w.pastReadOnly} <i>{w.onlyNow}</i></span></p>
    <div><Button onclick={copy}>{says || w.copyLink}</Button><i role="status">{says}</i><Button onclick={backToNow}>{w.backToNow}</Button></div>
  </section>
{/if}

<style>
  /* What stands on the bar uses the same names as everywhere: its ground is red, its ink the ground of the page. */
  .past { --bar: var(--red); --words: var(--ground); flex: none; display: flex; align-items: center; justify-content: space-between; gap: var(--s1) var(--s3); padding: var(--s1) var(--s4); background: var(--bar); }
  .past > * { --ground: var(--bar); --ink: var(--words); color: var(--ink); }
  p { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 var(--s3); line-height: 1.3; }
  b { font-variant-numeric: tabular-nums; }
  span { font-size: var(--small); }
  i { font-style: normal; }
  [role='status'] { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); } /* the button says it to who sees it */
  div { flex: none; display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--s1) var(--s2); }
  @media (max-width: 719px) { i { display: none; } .past { flex-wrap: wrap; } }
</style>
