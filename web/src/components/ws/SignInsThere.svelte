<!--
  SignInsThere: the question for each Claude account that nobody has signed in to in the cluster of
  this installation yet. Until then its agents share the container of this installation, so nobody waits for the
  answer, and the line above the page says so. "Not now" puts it away there for good, on every device: the settings go on
  asking. Only when an agent does nothing before the sign-in, that stands there as something the person has to do.
  The button opens Claude's own sign-in in a small container there.

  Props:
    asks         the open questions: account, label, agents, waits
    line         they stand under the top bar, one at a time and only when nothing there needs the person; else in the settings
    onchanged()  somebody is signed in there now, or it was put away
-->
<script>
  import ClaudeAccountConnect from '../setup/ClaudeAccountConnect.svelte';
  import Button from '../../parts/Button.svelte';
  import Notice, { standing } from '../../parts/Notice.svelte';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  let { asks = [], line = false, onchanged } = $props();
  const t = w.begin.signIn;
  let open = $state(''); // the account whose window is open
  let refused = $state({}); // account → why it could not be put away
  const needs = (a) => !!a.waits?.length;
  const shown = $derived(!line ? asks : asks.some(needs) ? asks.filter(needs) : standing() ? [] : asks.slice(0, 1));

  async function later(a) {
    refused = {};
    try { await ask('/setup', 'PUT', { sign_in_later: a.account }); await onchanged?.(); } catch (e) { refused = { [a.account]: e.message }; }
  }
</script>

{#snippet says(a)}
  {#if needs(a)}<b>{a.label}</b>{t.waits(a.waits.map((name) => calledOf(name)))}
  {:else}{@const words = line ? t.share : t.shareThere}{words[0]} <b>{a.label}</b> {words[1]}{/if}
{/snippet}
{#snippet button(a)}<Button onclick={() => (open = a.account)} aria-label={t.hereFor(a.label)}>{t.here}</Button>{/snippet}

{#each shown as a (a.account)}
  {#if line}
    <Notice needs={needs(a)} trouble={refused[a.account]} data-testid="sign-in-there">
      {@render says(a)}
      {#snippet actions()}{@render button(a)}{#if !needs(a)}<Button quiet onclick={() => later(a)} aria-label={t.laterFor(a.label)}>{t.later}</Button>{/if}{/snippet}
    </Notice>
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
