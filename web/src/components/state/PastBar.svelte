<!-- PastBar: the page shows an earlier moment. It says which, that nothing can be changed there, and leads back. -->
<script>
  import { backToNow, isPast, moves, seen } from '../../lib/moment.svelte.js';
  import w from '../../words/state.js';
  import './look.css';
</script>

{#if isPast() && !moves()}
  <section class="past" aria-label={w.past} data-testid="past">
    <p><b>{w.pastBar(seen())}</b> <span>{w.pastReadOnly} <i>{w.onlyNow}</i></span></p>
    <button onclick={backToNow}>{w.backToNow}</button>
  </section>
{/if}

<style>
  .past { flex: none; display: flex; align-items: center; justify-content: space-between; gap: 4px 14px; padding: 4px 16px; background: var(--red); color: var(--ground); }
  p { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 14px; margin: 0; line-height: 1.3; }
  b { font-weight: var(--w-strong); font-variant-numeric: tabular-nums; }
  span { font-size: var(--small); }
  i { font-style: normal; }
  button { flex: none; min-height: 44px; padding: 4px 12px; font: inherit; font-weight: var(--w-strong); color: inherit; background: none; border: 2px solid currentColor; cursor: pointer; }
  button:focus-visible { outline: 3px solid var(--ground); outline-offset: 2px; }
  @media (max-width: 719px) { i { display: none; } }
</style>
