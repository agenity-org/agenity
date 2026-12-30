<!--
  WsClosed: Agenity itself does not let this person in (docs/adr/0029). It says why, and what helps. The page goes on
  asking, so it opens by itself as soon as they may come in.

  Props:
    why   the words of the daemon
    out   somebody has taken them out; else nobody has said yet whose Agenity this is
-->
<script>
  import Icon from '../Icon.svelte';

  let { why = '', out = false } = $props();
</script>

<main class="whole" data-testid="closed">
  <div class="card">
    <div class="mark"><i><Icon name="wave" size={18} /></i>Agenity</div>
    <h1>{out ? 'You are not in this Agenity any more' : 'Nobody has said yet whose Agenity this is'}</h1>
    <p role="alert">{why}</p>
    <p>This page opens by itself as soon as you can come in.</p>
    <button onclick={() => location.reload()}>Load again</button>
  </div>
</main>

<style>
  .whole { position: fixed; inset: 0; display: grid; place-items: center; padding: 1rem; overflow-y: auto; background: var(--calm-bg); color: var(--calm-fg); }
  .card { display: flex; flex-direction: column; gap: 0.9rem; box-sizing: border-box; width: 100%; max-width: 32rem; padding: 2rem; border: 1px solid var(--calm-border); border-radius: 10px; background: var(--calm-surface); box-shadow: var(--calm-shadow-lg); }
  .mark { display: inline-flex; align-items: center; gap: 0.6rem; font-weight: 700; font-size: 1.25rem; letter-spacing: -0.015em; }
  .mark i { display: grid; place-items: center; width: 32px; height: 32px; border-radius: 10px; color: var(--calm-on-primary); background: var(--calm-primary); }
  h1 { margin: 0; font-size: 1.4rem; }
  p { margin: 0; font-size: 0.92rem; line-height: 1.55; color: var(--calm-fg-muted); overflow-wrap: anywhere; }
  p[role='alert'] { color: var(--calm-fg); }
  button { align-self: start; min-height: 44px; padding: 0 1rem; border: 1px solid var(--calm-border-strong); border-radius: 8px; background: transparent; color: var(--calm-fg); font: inherit; cursor: pointer; }
  button:hover { border-color: var(--calm-accent); }
</style>
