<!--
  WsTopLine — one line under the top bar for what stops all agents: the workspace does not
  answer, a sign-in has ended, or the memory is nearly used up. The window for a new one opens over the page.
  Below it stands who gets containers of their own after a sign-in in the cluster.

  Props:
    silent      the workspace does not answer
    sessions    as the workspace told them last
    memoryLow   what it says while the memory is nearly used up, else empty
    asksThere   the accounts with agents that nobody has signed in to in the cluster yet
    onchanged() a new sign-in is there
-->
<script>
  import ClaudeAccountConnect from '../v09/ClaudeAccountConnect.svelte';
  import SignInsThere from './SignInsThere.svelte';
  import { agentHalt } from '../../lib/agentHalt.js';
  import { kindOf, makerOf } from '../../lib/signIn.js';

  let { silent = false, sessions = [], memoryLow = '', asksThere = [], onchanged } = $props();

  let ended = $derived(sessions.find((s) => agentHalt(s) && s.halt.kind === 'sign_in'));
  let open = $state(''); // the account that gets a new sign-in
  let kind = $state('');
</script>

{#if silent}
  <div class="top-line" role="status">The workspace does not answer, trying again</div>
{/if}
{#if ended && !silent}
  <div class="top-line" role="status">
    <span>The {makerOf(ended)} sign-in has ended.</span>
    <button onclick={() => { kind = kindOf(ended); open = ended.claude_account; }}>Sign in again</button>
  </div>
{/if}
{#if memoryLow && !silent}
  <div class="top-line" role="status"><span>{memoryLow}</span></div>
{/if}
{#if !silent}<SignInsThere line asks={asksThere} {onchanged} />{/if}
{#if open}
  <ClaudeAccountConnect {kind} account={open} oncomplete={() => { open = ''; onchanged?.(); }} oncancel={() => (open = '')} />
{/if}

<style>
  .top-line {
    flex: 0 0 auto;
    display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 0.3rem 0.8rem;
    padding: 0.4rem 0.8rem; font-size: 0.84rem; font-weight: 600;
    color: var(--calm-warn-text); background: color-mix(in srgb, var(--calm-warn) 14%, var(--calm-surface));
    border-bottom: 1px solid var(--calm-border);
  }
  button {
    font: inherit; font-size: 0.8rem; cursor: pointer; padding: 0.2rem 0.7rem; border-radius: 6px;
    color: var(--calm-fg); background: var(--calm-surface); border: 1px solid var(--calm-border-strong);
  }
</style>
