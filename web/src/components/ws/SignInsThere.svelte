<!--
  SignInsThere: the question for each Claude account that nobody has signed in to in the cluster of
  this installation yet. Until then its agents work in this installation and share its container, so nobody waits for the
  answer, and only the settings ask. When an agent does nothing before the sign-in, Home says that too, under "For you".
  The button opens Claude's own sign-in in a small container there.

  Props:
    asks         the open questions: account, label, agents, waits
    home         they stand on Home, else in the settings
    onchanged()  somebody is signed in there now
-->
<script>
  import ClaudeAccountConnect from '../setup/ClaudeAccountConnect.svelte';
  import Button from '../../parts/Button.svelte';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { w } from '../../words/index.js';

  let { asks = [], home = false, onchanged } = $props();
  const t = w.begin.signIn;
  let open = $state(''); // the account whose window is open
</script>

{#each asks as a (a.account)}
  <div class="ask" class:home data-testid="sign-in-there">
    <p>{#if a.waits?.length}<b>{a.label}</b>{t.waits(a.waits.map((name) => calledOf(name)))}{:else}{t.share[0]} <b>{a.label}</b> {t.share[1]}{/if}</p>
    <Button onclick={() => (open = a.account)} aria-label={t.hereFor(a.label)}>{t.here}</Button>
  </div>
{/each}
{#if open}
  <ClaudeAccountConnect there account={open} oncomplete={() => { open = ''; onchanged?.(); }} oncancel={() => (open = '')} />
{/if}

<style>
  .ask { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s4); margin: var(--s2) 0; margin-inline-start: 32px; font-size: var(--small); }
  .home { margin-inline-start: 0; font-size: inherit; }
  p { flex: 1 1 16rem; min-width: 0; margin: 0; overflow-wrap: anywhere; }
</style>
