<!--
  Home: what waits for this person, under how far the project is (components/home, components/state).

    nobody    there are no agents: then it says how to begin
    asks      Agenity is not set up (Begin says it)
    onstarted
-->
<script>
  import HomeView from '../components/home/HomeView.svelte';
  import Hero from '../components/state/Hero.svelte';
  import Button from '../parts/Button.svelte';
  import { itself } from '../lib/chats.svelte.js';
  import { here, to } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { choose } from '../lib/project.svelte.js';
  import { size } from '../lib/size.svelte.js';
  import { w } from '../words/index.js';
  import { showAgent, showTicket } from './does.svelte.js';
  import Later from './Later.svelte';
  import More from './More.svelte';

  let { nobody = false, asks = $bindable(false), onstarted = () => {} } = $props();
  const f = w.frame;
</script>

{#snippet hero(team)}{#key team}<Hero {team} onticket={(n) => showTicket(team, n)} />{/key}{/snippet}
<!-- On a phone State has no name in the bar. -->
{#snippet onward(team)}<Button href={to('state')} onclick={() => choose(team, { replace: true })}>{f.toState}</Button>{/snippet}
{#snippet more()}<More />{/snippet}

{#if nobody && !itself()}<Later is="begin" sessions={live.sessions} {onstarted} bind:asks />
{:else}<HomeView project={here.project || undefined} onproject={(name) => choose(name || '')} onwork={showAgent} {hero} state={size.rail ? null : onward} corner={size.rail ? null : more} />{/if}
