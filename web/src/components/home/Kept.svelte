<!--
  Kept: what the person has kept for themselves, of all projects, and where it lies. It is read when they
  open it.

  Props:
    count     how many there are
    onsent()  one was taken away
-->
<script>
  import { dropKept, keptForMe, whenWas } from '../../lib/home.svelte.js';
  import Words from '../chat/Words.svelte';
  import Shown from './Shown.svelte';

  let { count, onsent = () => {} } = $props();

  let open = $state(false), got = $state(null), wrong = $state(''), sure = $state('');
  async function load() {
    const r = await keptForMe();
    wrong = r.error || '';
    if (!r.error) got = r;
  }
  $effect(() => { void count; if (open) load(); });
  async function drop(id) {
    if (sure !== id) { sure = id; return; }
    sure = '';
    wrong = await dropKept(id);
    await load();
    onsent();
  }
</script>

<details bind:open data-testid="kept">
  <summary>Kept for you: {count}</summary>
  {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
  {#if got}
    {#if got.kept.length}<p class="hint">It lies in the folder {got.folder}, on the computer where Agenity runs. Nobody else sees it here.</p>{/if}
    <ul>
      {#each got.kept as k (k.id)}
        <li>
          <div class="says"><Words text={k.text} repo={k.repo} by={k.from} /></div>
          <p class="by">{[k.from, k.team].filter(Boolean).join(' · ')} · kept {whenWas(k.kept)}</p>
          <Shown files={k.files} at={`/api/v1/kept/${encodeURIComponent(k.id)}/files/`} />
          <button type="button" class:sure={sure === k.id} onclick={() => drop(k.id)} onblur={() => { sure = ''; }}>{sure === k.id ? 'Press again to delete it' : 'Delete'}</button>
        </li>
      {/each}
    </ul>
  {:else if !wrong}<p class="hint" role="status">Loading …</p>{/if}
</details>

<style>
  details { margin-top: 1rem; }
  summary { min-height: 44px; line-height: 44px; font-size: 0.9rem; font-weight: 600; color: var(--calm-fg-muted); cursor: pointer; }
  ul { list-style: none; margin: 0; padding: 0; }
  li { padding: 0.75rem 0; border-top: 1px solid var(--calm-border); font-size: 0.93rem; line-height: 1.5; overflow-wrap: anywhere; }
  p { margin: 0; }
  .by, .hint { font-size: 0.84rem; color: var(--calm-fg-muted); overflow-wrap: anywhere; }
  .hint { margin-bottom: 0.7rem; }
  .wrong { font-size: 0.88rem; color: var(--calm-danger-text); }
  li > button { min-height: 44px; padding: 0; font: inherit; font-size: 0.86rem; font-weight: 600; color: var(--calm-fg-muted); background: none; border: 0; cursor: pointer; }
  li > button:hover { text-decoration: underline; }
  li > .sure { color: var(--calm-danger-text); }
  button:focus-visible, summary:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; border-radius: 6px; }
</style>
