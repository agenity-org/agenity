<!-- Beside: on a wide page the conversation stands at the right of every place, always the one that was open last. -->
<script>
  import Conversation from '../components/chat/Conversation.svelte';
  import Button from '../parts/Button.svelte';
  import Waiting from '../parts/Waiting.svelte';
  import { chats, nowTalking } from '../lib/chats.svelte.js';
  import { go, here, to } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { helpersOf } from '../lib/agent.js';
  import { w } from '../words/index.js';
  import { showAgent } from './does.svelte.js';
  const chat = $derived(nowTalking());
</script>

<aside aria-label={w.frame.conversation}>
  {#if chat}
    {#key chat.name}<Conversation {chat} session={live.shown.find((s) => s.name === chat.name)} helpers={helpersOf(chat, chats(), live.shown)} back={here.place !== 'talk' && chats().length > 1} elsewhere={chats().some((c) => c.unread && c !== chat)} begins={here.place === 'talk'} onback={() => go(to('talk'))} onwork={showAgent} />{/key}
  {:else if chats()}<p>{w.frame.nobodyToTalk}</p>{#if chats().length}<p><Button quiet href={to('talk')}>{w.frame.allTalks}</Button></p>{/if}
  {:else}<div class="pad"><Waiting what={w.frame.the.conversation} /></div>{/if}
</aside>

<style>
  aside { flex: 0 0 auto; width: var(--size-talk); box-sizing: border-box; min-height: 0; display: flex; flex-direction: column; border-inline-start: 1px solid var(--line); }
  p { margin: 0; padding: var(--s4); color: var(--soft); }
  .pad { padding: var(--s4); }
</style>
