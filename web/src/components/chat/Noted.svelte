<!--
  Noted: under a message of the person, which sentences of it Agenity has noted and where they hold (docs/adr/0042). One tap takes one back, another
  one lets it hold in all projects.

    all        what was noted of this message
    not        something of it was not noted, because it looks like a password or a key
    body       the message: a sentence that is all of it is not said again
    onchanged  its promise says when the conversation knows it
-->
<script>
  import { inOneLine } from '../../lib/home.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  let { all = [], not = false, body = '', onchanged = async () => {} } = $props();
  const t = w.mine;
  let busy = $state(''), wrong = $state(''), took = $state(false);
  async function does(n, how, what) {
    if (busy) return;
    busy = n.id; wrong = ''; took = false;
    try { await ask(`/mine/${encodeURIComponent(n.id)}`, how, what); await onchanged(); took = how === 'DELETE'; }
    catch (e) { wrong = e.message; }
    busy = '';
  }
</script>

{#each all as n (n.id)}
  <div class="noted" data-testid="noted">
    <p>{t.noted(n.project && n.team)}{#if n.text !== body.trim()}: <q dir="auto">{inOneLine(n.text, 120)}</q>{/if}</p>
    <button type="button" aria-busy={busy === n.id || undefined} onclick={() => does(n, 'DELETE')}>{t.takeBack}</button>
    {#if n.project}<button type="button" aria-busy={busy === n.id || undefined} onclick={() => does(n, 'PATCH', { team: '' })}>{t.widen}</button>{/if}
  </div>
{/each}
{#if not}<p class="not" data-testid="not-noted">{t.notNoted}</p>{/if}
{#if took || wrong}<p class="came" class:wrong role="status">{wrong || t.tookBack}</p>{/if}

<style>
  .noted { display: flex; flex-wrap: wrap; justify-content: flex-end; align-items: center; column-gap: var(--s3); max-width: min(85%, 36rem); margin-top: 0.2rem; font-size: var(--small); color: var(--soft); text-align: end; }
  p { margin: 0; overflow-wrap: anywhere; }
  button { min-height: var(--size-tap); padding: 0; border: 0; background: none; color: var(--ink); font: inherit; font-weight: var(--w-strong); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  button:focus-visible { outline: var(--size-ring) solid var(--ink); outline-offset: 2px; }
  .not { max-width: min(85%, 36rem); margin-top: 0.3rem; font-size: var(--small); color: var(--soft); text-align: end; }
  .came { margin-top: 0.3rem; font-size: var(--small); color: var(--soft); }
  .came.wrong { color: var(--red); font-weight: var(--w-strong); }
</style>
