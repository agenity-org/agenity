<!--
  TakeOver: an agent works for somebody else, on what that one has connected (docs/adr/0062, 3). One press makes its work the person's own, and it
  goes on with what they have connected themselves.

    agent   its name
    says    why the person cannot give it work now
-->
<script>
  import { refresh } from '../../lib/live.svelte.js';
  import { ask } from '../../lib/setup.js';
  import Button from '../../parts/Button.svelte';
  import { w } from '../../words/index.js';

  let { agent, says } = $props();
  const p = w.people.inProject;
  let busy = $state(false), wrong = $state(''), done = $state(false);

  async function take() {
    if (busy) return;
    busy = true; wrong = '';
    try { await ask(`/sessions/${encodeURIComponent(agent)}/take-over`, 'POST'); done = true; refresh(); } catch (e) { wrong = e?.message || String(e); }
    busy = false;
  }
</script>

<div data-testid="take-over">
  <p role="status">{done ? p.takesOver : says}</p>
  {#if !done}<Button {busy} onclick={take}>{p.takeOver}</Button>{/if}
  {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
</div>

<style>
  div { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s4); }
  p { flex: 1 1 17rem; min-width: 0; margin: 0; overflow-wrap: anywhere; }
  .wrong { flex-basis: 100%; color: var(--red); font-weight: var(--w-strong); }
</style>
