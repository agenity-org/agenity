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
  import ClaudeAccountConnect from '../setup/ClaudeAccountConnect.svelte';
  import SignInsThere from './SignInsThere.svelte';
  import Button from '../../parts/Button.svelte';
  import Notice from '../../parts/Notice.svelte';
  import { w } from '../../words/index.js';
  import { agentHalt } from '../../lib/agentHalt.js';
  import { kindOf, makerOf } from '../../lib/signIn.js';

  const p = w.plan;
  let { silent = false, sessions = [], memoryLow = '', asksThere = [], onchanged } = $props();

  let ended = $derived(sessions.find((s) => agentHalt(s) && s.halt.kind === 'sign_in'));
  let open = $state(''); // the account that gets a new sign-in
  let kind = $state('');
</script>

{#if silent}<Notice>{p.silent}</Notice>{/if}
{#if ended && !silent}
  <Notice needs>
    {p.ended(makerOf(ended))}
    {#snippet actions()}<Button onclick={() => { kind = kindOf(ended); open = ended.claude_account; }}>{p.signIn}</Button>{/snippet}
  </Notice>
{/if}
{#if memoryLow && !silent}<Notice>{memoryLow}</Notice>{/if}
{#if !silent}<SignInsThere line asks={asksThere} {onchanged} />{/if}
{#if open}
  <ClaudeAccountConnect {kind} account={open} oncomplete={() => { open = ''; onchanged?.(); }} oncancel={() => (open = '')} />
{/if}
