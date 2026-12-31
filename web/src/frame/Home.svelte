<!--
  Home: how far the project is, and how much waits for this person, as a pane of Side by side (Watch). The page Home is components/home/HomePage.

    nobody    there are no agents: then it says how to begin
    asks      Agenity is not set up (Begin says it)
    onstarted
-->
<script>
  import HomePage from '../components/home/HomePage.svelte';
  import { itself } from '../lib/chats.svelte.js';
  import { here } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { showTicket } from './does.svelte.js';
  import Later from './Later.svelte';

  let { nobody = false, asks = $bindable(false), onstarted = () => {} } = $props();
</script>

{#if nobody && !itself()}<Later is="begin" sessions={live.sessions} {onstarted} bind:asks />
{:else}<HomePage pane project={here.project} onopen={(number, project) => showTicket(project, number)} />{/if}
