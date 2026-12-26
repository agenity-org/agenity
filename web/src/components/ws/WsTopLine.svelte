<!--
  WsTopLine — one line under the top bar for what stops the whole page: the workspace does
  not answer, or the Claude sign-in has ended. The dialog for a new sign-in opens right
  there, over the panes, so that no terminal changes its size.

  Props:
    silent      the workspace does not answer
    sessions    as the workspace told them last
    onchanged() a new sign-in is there
-->
<script>
  import ClaudeAccountConnect from '../v09/ClaudeAccountConnect.svelte';
  import { agentHalt } from '../../lib/agentHalt.js';

  let { silent = false, sessions = [], onchanged } = $props();

  let ended = $derived(sessions.find((s) => agentHalt(s) && s.halt.kind === 'sign_in'));
  let open = $state(false);
  $effect(() => { if (!ended) open = false; });
</script>

{#if silent}
  <div class="top-line" role="status">The workspace does not answer, trying again</div>
{/if}
{#if ended && (open || !silent)}
  <div class="top-line" role="status">
    <span>The Claude sign-in has ended.</span>
    <button onclick={() => (open = !open)} aria-expanded={open}>{open ? 'Close' : 'Connect again'}</button>
    {#if open}
      <div class="connect" role="dialog" aria-label="Connect Claude again">
        <ClaudeAccountConnect autostart replaces={ended.claude_account}
          oncomplete={() => { open = false; onchanged?.(); }} oncancel={() => (open = false)} />
      </div>
    {/if}
  </div>
{/if}

<style>
  .top-line {
    position: relative; z-index: 25; flex: 0 0 auto;
    display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 0.3rem 0.8rem;
    padding: 0.4rem 0.8rem; font-size: 0.84rem; font-weight: 600;
    color: var(--calm-warn-text); background: color-mix(in srgb, var(--calm-warn) 14%, var(--calm-surface));
    border-bottom: 1px solid var(--calm-border);
  }
  button {
    font: inherit; font-size: 0.8rem; cursor: pointer; padding: 0.2rem 0.7rem; border-radius: 6px;
    color: var(--calm-fg); background: var(--calm-surface); border: 1px solid var(--calm-border-strong);
  }
  .connect {
    position: absolute; top: 100%; left: 50%; transform: translateX(-50%);
    width: min(34rem, calc(100vw - 1rem)); font-weight: 400; box-shadow: var(--calm-shadow-lg);
  }
  .connect :global(.claude-connect) { margin: 0; }
</style>
