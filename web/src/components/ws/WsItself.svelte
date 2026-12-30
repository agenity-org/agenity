<!--
  WsItself: Agenity itself among the agents. It belongs to no project and has no terminal here, so
  this says on what it runs, whether it works, and leads to its chat.
-->
<script>
  import Face from '../chat/Face.svelte';
  import { itselfAlways, page, runsOn } from '../../lib/chats.svelte.js';

  const chat = $derived(itselfAlways());
  const STATE = { works: 'It answers at the moment', starts: 'It is starting' };
  const state = $derived(chat?.state === 'off' ? `It cannot answer now: ${chat.why}` : STATE[chat?.state] ?? 'Ready');
</script>

{#if chat}
  <button type="button" class="itself" onclick={() => page.showsChat(chat.name)} data-testid="agent-itself">
    <Face {chat} size={34} />
    <span class="is">
      <b>Agenity</b>
      <span>{runsOn(chat) || 'Above all your projects'}</span>
      <span class:off={chat.state === 'off'}>{state}</span>
    </span>
  </button>
{/if}

<style>
  .itself { flex: 0 0 auto; box-sizing: border-box; display: flex; align-items: center; gap: 0.7rem; width: 100%; min-height: 44px; padding: 0.55rem 0.7rem; text-align: left; font: inherit; color: var(--calm-fg); background: var(--calm-surface); border: 1px solid var(--calm-border); border-radius: 12px; cursor: pointer; }
  .itself:hover { background: var(--calm-chip-hover); }
  .itself:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; }
  .is { min-width: 0; display: flex; flex-direction: column; font-size: 0.82rem; line-height: 1.4; }
  .is b { font-size: 0.92rem; }
  .is span { color: var(--calm-fg-muted); overflow-wrap: anywhere; }
  .is .off { color: var(--calm-danger-text); }
</style>
