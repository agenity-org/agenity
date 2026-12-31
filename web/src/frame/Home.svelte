<!--
  Home: what waits for this person, under how far the project is (components/home, components/state).

    nobody    there are no agents: then it says how to begin
    asks      Agenity is not set up (Begin says it)
    onstarted
    onwork(name)   to see what an agent does. Without it at the agent
    pane      it stands beside others: the ways on are at the top of the page
-->
<script>
  import HomeView from '../components/home/HomeView.svelte';
  import Hero from '../components/state/Hero.svelte';
  import OneMoment from '../components/state/OneMoment.svelte';
  import Button from '../parts/Button.svelte';
  import { itself } from '../lib/chats.svelte.js';
  import { here, plain, to } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { choose } from '../lib/project.svelte.js';
  import { size } from '../lib/size.svelte.js';
  import { to as addressOf } from '../lib/ticket.svelte.js';
  import { w } from '../words/index.js';
  import { showAgent, showTicket } from './does.svelte.js';
  import Later from './Later.svelte';
  import More from './More.svelte';

  let { nobody = false, asks = $bindable(false), onstarted = () => {}, onwork = showAgent, pane = false } = $props();
  const f = w.frame, bare = $derived(pane || size.rail);
  // A ticket opens over Home. One of an agent without a project is in the repository of that agent.
  function sheetOf(ticket, team, agent = '') {
    if (!team && !agent) return null;
    const project = team || 'default', of = team ? '' : agent;
    return { href: addressOf({ project, number: ticket.number, agent: of }), onclick: (e) => { if (!plain(e)) return; e.preventDefault(); showTicket(project, ticket.number, { title: ticket.title, agent: of }); } };
  }
</script>

{#snippet hero(team)}{#key team}<Hero {team} onticket={(n) => showTicket(team, n)} />{/key}{/snippet}
<!-- On a phone State has no name in the bar. -->
{#snippet onward(team)}<Button href={to('state')} onclick={() => choose(team, { replace: true })}>{f.toState}</Button>{/snippet}
{#snippet more()}<More />{/snippet}

<OneMoment>
{#if nobody && !itself()}<Later is="begin" sessions={live.sessions} {onstarted} bind:asks />
{:else}<HomeView project={here.project || undefined} onproject={(name) => choose(name || '')} {onwork} {sheetOf} {hero} state={bare ? null : onward} corner={bare ? null : more} />{/if}
</OneMoment>
