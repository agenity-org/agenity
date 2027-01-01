<!-- Beside: the conversation at the right of a page, on a wide one, from when the person has opened it until they close it. -->
<script>
  import Conversation from '../components/chat/Conversation.svelte';
  import Button from '../parts/Button.svelte';
  import Waiting from '../parts/Waiting.svelte';
  import { chats, nowTalking } from '../lib/chats.svelte.js';
  import { go, to } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { helpersOf } from '../lib/agent.js';
  import { w } from '../words/index.js';
  import { showAgent } from './does.svelte.js';
  import { closeTalk } from './leads.svelte.js';
  const chat = $derived(nowTalking()), many = $derived((chats() || []).length > 1);
</script>

{#snippet close()}<span class="close"><Button sign="close" label={w.frame.closeTalk} onclick={closeTalk} data-testid="close-talk" /></span>{/snippet}

<aside aria-label={w.frame.conversation}>
  {#if chat}
    {#key chat.name}<Conversation {chat} session={live.shown.find((s) => s.name === chat.name)} helpers={helpersOf(chat, chats(), live.shown)} back={many} elsewhere={chats().some((c) => c.unread && c !== chat)} corner={close} begins={false} onback={() => go(to('agents'))} onwork={showAgent} />{/key}
  {:else}
    {@render close()}
    {#if chats()}<p>{w.frame.nobodyToTalk}</p>{#if chats().length}<p><Button quiet href={to('agents', '', '', { project: '' })}>{w.frame.allTalks}</Button></p>{/if}
    {:else}<div class="pad"><Waiting what={w.frame.the.conversation} /></div>{/if}
  {/if}
</aside>

<style>
  aside { position: relative; flex: 0 0 auto; width: var(--size-talk); box-sizing: border-box; min-height: 0; display: flex; flex-direction: column; border-inline-start: 1px solid var(--line); }
  p { margin: 0; padding: var(--s4); color: var(--soft); }
  .pad { padding: var(--s4); }
  .close { position: absolute; z-index: 1; inset-block-start: 9px; inset-inline-end: calc(var(--side) - 10px); }
</style>
