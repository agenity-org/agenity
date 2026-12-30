<!--
  Talk: with whom the person can speak, and one of these conversations. Where the conversation stands beside the page, this is the list alone.

    nobody    there are no agents: where Agenity itself cannot answer either, it says how to begin
-->
<script>
  import Chat from '../components/chat/Chat.svelte';
  import { aloud } from '../lib/aloud.svelte.js';
  import { choose, itself } from '../lib/chats.svelte.js';
  import { go, here, to } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { size } from '../lib/size.svelte.js';
  import { showAgent } from './does.svelte.js';
  import Later from './Later.svelte';
  import More from './More.svelte';

  let { nobody = false, onstarted = () => {} } = $props();
  $effect(() => { if (here.place === 'talk' && here.what) choose(here.what); });
</script>

{#snippet corner()}<More />{/snippet}

{#if nobody && !itself()}<Later is="begin" sessions={live.sessions} {onstarted} />{:else}
<div class="talk"><Chat sessions={live.shown} list={size.talk} one={here.what} onopen={(name) => { go(to('talk', name)); if (name) aloud.opens(name); }} onwork={showAgent} room={to('room')} corner={size.rail ? null : corner} /></div>
{/if}

<style>
  .talk { flex: 1; min-height: 0; }
</style>
