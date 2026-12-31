<!-- WsItselfDetails: Agenity itself in the pane Details, when the person has chosen it among the agents. -->
<script>
  import Button from '../../parts/Button.svelte';
  import { w } from '../../words/index.js';
  import Face from '../chat/Face.svelte';
  import { page } from '../../lib/chats.svelte.js';
  import { ITSELF, askModel, onWhat, seenItself, stateOf, untilOf, usedOf } from '../../lib/itself.svelte.js';
  let { named = true } = $props(); // false where its name stands above it
  const is = $derived(seenItself()), a = w.agent;
</script>

{#if is}
  <div class="details" class:named data-testid="itself-details">
    {#if named}<div class="who"><Face chat={is} size={44} /><h3>{ITSELF}</h3></div>{/if}
    <p class="soft">{a.itself}</p>
    <dl>
      <dt>{a.runsOn}</dt><dd>{onWhat(is)}</dd>
      <dt>{a.doesNow}</dt><dd class:off={is.state === 'off'}>{stateOf(is)}</dd>
      {#if usedOf(is)}<dt>{a.subscription}</dt><dd>{untilOf(is)}</dd>{/if}
    </dl>
    <div class="actions"><Button onclick={() => askModel()}>{a.changeModel}</Button><Button onclick={() => page.showsChat(ITSELF)}>{a.openChat}</Button></div>
  </div>
{/if}

<style>
  .details { height: 100%; max-width: 44rem; overflow-y: auto; padding: 0 0 var(--s4); display: flex; flex-direction: column; gap: var(--s4); }
  .named { padding: var(--s4); }
  .who { display: flex; align-items: center; gap: var(--s3); }
  .soft, dt { color: var(--soft); font-size: var(--small); }
  dd { margin-bottom: var(--s3); overflow-wrap: anywhere; }
  .off { color: var(--red); }
  .actions { display: flex; flex-wrap: wrap; gap: var(--s2); }
</style>
