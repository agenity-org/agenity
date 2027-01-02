<!--
  SignInsThere: the question for each account of a subscription that nobody has signed in to in the cluster of
  this installation yet. Until then its agents work in this installation and share its container, so nobody waits for the
  answer, and only the settings ask. When an agent does nothing before the sign-in, Home says that too, under "For you".
  The button opens the sign-in of its maker's own program in a small container there.

  Props:
    asks         the open questions: account, kind, label, agents, waits
    home         they stand on Home, else in the settings
    onchanged()  somebody is signed in there now
-->
<script>
  import ClaudeAccountConnect from '../setup/ClaudeAccountConnect.svelte';
  import Button from '../../parts/Button.svelte';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { signInOf } from '../../lib/signIn.js';
  import { w } from '../../words/index.js';

  let { asks = [], home = false, onchanged } = $props();
  const t = w.begin.signIn;
  const maker = (a) => signInOf(a.kind).maker;
  let open = $state(null); // the one whose window is open
</script>

{#each asks as a (a.account)}
  <div class="ask" class:home data-testid="sign-in-there">
    <p>{#if a.waits?.length}<b>{a.label}</b>{t.waits(a.waits.map((name) => calledOf(name)), maker(a))}{:else}{t.share} <b>{a.label}</b> {t.shareWhat(maker(a))}{/if}</p>
    <Button onclick={() => (open = a)} aria-label={t.hereFor(a.label, maker(a))}>{t.here(maker(a))}</Button>
  </div>
{/each}
{#if open}
  <ClaudeAccountConnect there kind={open.kind} account={open.account} oncomplete={() => { open = null; onchanged?.(); }} oncancel={() => (open = null)} />
{/if}

<style>
  .ask { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s4); margin: var(--s2) 0; margin-inline-start: 32px; font-size: var(--small); }
  .home { margin-inline-start: 0; font-size: inherit; }
  p { flex: 1 1 16rem; min-width: 0; margin: 0; overflow-wrap: anywhere; }
</style>
