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
  import ClaudeAccountConnect from '../v09/ClaudeAccountConnect.svelte';

  let { asks = [], line = false, onchanged } = $props();
  let open = $state(''); // the account whose window is open
</script>

{#each asks as a (a.account)}
  <div class="ask" class:line role={line ? 'status' : undefined} data-testid="sign-in-there">
    <span>Sign in once more for <b>{a.label}</b>, then its agents get containers of their own.</span>
    <button type="button" onclick={() => (open = a.account)} aria-label={`Sign in for ${a.label}`}>Sign in</button>
  </div>
{/each}
{#if open}
  <ClaudeAccountConnect there account={open} oncomplete={() => { open = ''; onchanged?.(); }} oncancel={() => (open = '')} />
{/if}

<style>
  .ask { display: flex; flex-wrap: wrap; align-items: center; gap: 0.3rem 0.8rem; margin: 0.35rem 0 0.35rem 1.65rem; }
  .ask span { flex: 0 1 auto; min-width: 0; overflow-wrap: anywhere; }
  .line {
    flex: 0 0 auto; justify-content: center; margin: 0; padding: 0.4rem 0.8rem; font-size: 0.84rem;
    color: var(--calm-fg); background: var(--calm-surface); border-bottom: 1px solid var(--calm-border);
  }
  button {
    font: inherit; font-size: 0.8rem; cursor: pointer; padding: 0.2rem 0.7rem; border-radius: 6px; flex: 0 0 auto;
    color: var(--calm-fg); background: var(--calm-surface); border: 1px solid var(--calm-border-strong);
  }
</style>
