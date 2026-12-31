<!--
  SignInsThere: the question for each Claude account that nobody has signed in to in the cluster of
  this installation yet. Until then its agents work in this installation, so nobody waits for the
  answer. The button opens Claude's own sign-in in a small container there.

  Props:
    asks         the open questions: account, label, agents
    line         they stand under the top bar, else in the settings
    onchanged()  somebody is signed in there now
-->
<script>
  import ClaudeAccountConnect from '../setup/ClaudeAccountConnect.svelte';
  import Button from '../../parts/Button.svelte';
  import Notice from '../../parts/Notice.svelte';
  import { w } from '../../words/index.js';

  let { asks = [], line = false, onchanged } = $props();
  const t = w.begin.signIn;
  let open = $state(''); // the account whose window is open
</script>

{#snippet says(a)}{t.onceMore[0]} <b>{a.label}</b>{t.onceMore[1]}{/snippet}
{#snippet button(a)}<Button onclick={() => (open = a.account)} aria-label={t.hereFor(a.label)}>{t.here}</Button>{/snippet}

{#each asks as a (a.account)}
  {#if line}
    <Notice data-testid="sign-in-there">{@render says(a)}{#snippet actions()}{@render button(a)}{/snippet}</Notice>
  {:else}
    <div class="ask" data-testid="sign-in-there"><p>{@render says(a)}</p>{@render button(a)}</div>
  {/if}
{/each}
{#if open}
  <ClaudeAccountConnect there account={open} oncomplete={() => { open = ''; onchanged?.(); }} oncancel={() => (open = '')} />
{/if}

<style>
  .ask { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s4); margin: var(--s2) 0; margin-inline-start: 32px; font-size: var(--small); }
  p { flex: 1 1 16rem; min-width: 0; overflow-wrap: anywhere; }
</style>
