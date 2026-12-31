<!--
  Talk: the page Chat: with whom the person can speak, and one of these conversations. A phone shows one or the other.

    project   only those of this project, and Agenity itself; '' for all of them
-->
<script>
  import Chat from '../components/chat/Chat.svelte';
  import { aloud } from '../lib/aloud.svelte.js';
  import { choose } from '../lib/chats.svelte.js';
  import { go, here, to } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { showAgent } from './does.svelte.js';

  let { project = '' } = $props();
  $effect(() => { if (here.place === 'chat' && here.what) choose(here.what); });
</script>

<div class="talk"><Chat sessions={live.shown} {project} one={here.under.what} onopen={(name) => { go(to('chat', name)); if (name) aloud.opens(name); }} onwork={showAgent} room={to('room')} /></div>

<style>
  .talk { flex: 1; min-height: 0; }
</style>
