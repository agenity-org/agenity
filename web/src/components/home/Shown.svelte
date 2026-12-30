<!--
  Shown: the files that came with something to look at. One of them is open, as a picture, a page or a text.
  An agent wrote them, so they stand in the frame that can do nothing (ws/WsPreview.svelte).

  Props:
    files     [{ name, size }]
    at        the address of the first one without its number: /api/v1/for-you/<id>/files/
    opens     whether the first one stands open at once, when it is a small one
-->
<script>
  import { looksLike } from '../../lib/preview.js';
  import WsPreview from '../ws/WsPreview.svelte';

  let { files, at, opens = false } = $props();

  const SMALL = 2 << 20, MOST = 10 << 20; // bytes
  const all = $derived(files.map((f, n) => ({ id: String(n), path: f.name, size: f.size, name: f.name.split('/').pop(), shows: !!looksLike(f.name) && f.size <= MOST })));
  let chosen = $state(null); // the ID of one, '' for none, null while they chose nothing
  const first = $derived(opens ? all.find((f) => f.shows && f.size <= SMALL)?.id : undefined);
  const open = $derived(all.find((f) => f.id === (chosen ?? first)));

  const large = (bytes) => (bytes < 1000 ? `${bytes} bytes` : bytes < 1e6 ? `${Math.round(bytes / 1000)} KB` : `${(bytes / 1e6).toFixed(1)} MB`);
</script>

{#if all.length}
  <div class="files" data-testid="shown">
    <ul>
      {#each all as f (f.id)}
        <li>
          {#if f.shows}<button type="button" aria-expanded={open === f} onclick={() => { chosen = open === f ? '' : f.id; }}>{f.name}</button>{:else}<span>{f.name}</span>{/if}
          <a href={at + f.id} download={f.name} aria-label={`Download ${f.name}, ${large(f.size)}`}>{large(f.size)} ↓</a>
        </li>
      {/each}
    </ul>
    {#if open}<div class="open">{#key open.id}<WsPreview address={(id) => at + id} file={open} lying={all} low />{/key}</div>{/if}
  </div>
{/if}

<style>
  .files { margin-top: 0.6rem; }
  ul { display: flex; flex-wrap: wrap; gap: 0.4rem 1rem; list-style: none; margin: 0; padding: 0; }
  li { display: inline-flex; align-items: center; gap: 0.5rem; max-width: 100%; min-width: 0; font-size: 0.88rem; }
  button { min-width: 0; min-height: 44px; padding: 0; font: inherit; font-weight: 600; text-align: left; overflow-wrap: anywhere; color: var(--calm-accent-text); background: none; border: 0; cursor: pointer; }
  button:hover { text-decoration: underline; }
  button::before { content: '▸ '; }
  button[aria-expanded='true']::before { content: '▾ '; }
  span { overflow-wrap: anywhere; }
  a { flex: 0 0 auto; display: inline-flex; align-items: center; min-height: 44px; color: var(--calm-fg-muted); font-size: 0.82rem; text-decoration: none; }
  a:hover { text-decoration: underline; }
  button:focus-visible, a:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; border-radius: 6px; }
  .open { display: flex; flex-direction: column; margin-top: 0.3rem; }
</style>
