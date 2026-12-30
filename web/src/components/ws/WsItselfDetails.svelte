<!-- WsItselfDetails: Agenity itself in the pane Details, when the person has chosen it among the agents. -->
<script>
  import Face from '../chat/Face.svelte';
  import { page } from '../../lib/chats.svelte.js';
  import { ITSELF, askModel, onWhat, seenItself, stateOf, untilOf, usedOf } from '../../lib/itself.svelte.js';
  const is = $derived(seenItself());
</script>

{#if is}
  <div class="details" data-testid="itself-details">
    <div class="who"><Face chat={is} size={36} /><b>{ITSELF}</b></div>
    <p>It stands above all your projects. It gives the leads what you say, and tells you what they report.</p>
    <dl>
      <dt>Runs on</dt><dd>{onWhat(is)}</dd>
      <dt>Now</dt><dd class:off={is.state === 'off'}>{stateOf(is)}</dd>
      {#if usedOf(is)}<dt>Subscription</dt><dd>{untilOf(is)}</dd>{/if}
    </dl>
    <button type="button" onclick={() => askModel()}>Change the model</button>
    <button type="button" onclick={() => page.showsChat(ITSELF)}>Open the chat</button>
  </div>
{/if}

<style>
  .details { height: 100%; box-sizing: border-box; overflow-y: auto; padding: 0.9rem; display: flex; flex-direction: column; gap: 0.6rem; font-size: 0.82rem; line-height: 1.45; }
  .who { display: flex; align-items: center; gap: 0.6rem; font-size: 0.95rem; }
  p { margin: 0; color: var(--calm-fg-muted); }
  dl { margin: 0 0 0.4rem; }
  dt { font-size: 0.74rem; color: var(--calm-fg-muted); }
  dd { margin: 0 0 0.5rem; overflow-wrap: anywhere; }
  .off { color: var(--calm-warn-text); }
  button { min-height: 36px; background: var(--calm-chip); color: var(--calm-fg); border: 1px solid var(--calm-border); border-radius: 8px; font: inherit; font-size: 0.8rem; cursor: pointer; }
  button:hover { background: var(--calm-chip-hover); }
  button:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 1px; }
</style>
