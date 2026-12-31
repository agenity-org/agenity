<!--
  NotSent: one line above the page for what this person wrote and Agenity did not take, wherever they are by now. In front of the
  conversation it stands under the message itself. When the agent is gone nobody can look at it there, so the words stand here.
-->
<script>
  import { aloud } from '../../lib/aloud.svelte.js';
  import { chatOf, fullTitle, page } from '../../lib/chats.svelte.js';
  import { notTaken, throwAway } from '../../lib/written.svelte.js';
  import Button from '../../parts/Button.svelte';
  import Notice from '../../parts/Notice.svelte';
  import { w } from '../../words/index.js';

  const t = w.chat;
  const one = $derived(notTaken().find((m) => !aloud.boxes.some((b) => b.name === m.to))); // one after the other: each needs a decision
  const chat = $derived(one?.to && chatOf(one.to));
</script>

{#if one}
  <Notice needs data-testid="not-sent">
    {t.notTaken(one.to && (chat ? fullTitle(chat) : one.to), one.why)}
    {#if !chat}<span class="words">{one.body}</span>{/if}
    {#snippet actions()}
      {#if chat}<Button onclick={() => page.showsChat(one.to)}>{t.look}</Button>{/if}
      <Button quiet onclick={() => throwAway(one.id)}>{t.drop}</Button>
    {/snippet}
  </Notice>
{/if}

<style>
  .words { display: block; max-height: 30vh; margin-top: var(--s1); overflow-y: auto; white-space: pre-wrap; user-select: text; }
</style>
