<!--
  Page: what stands in the middle, by the address (docs/adr/0064). Each page is a component of its part of the work, and all of them get the same:

    project       the project that the page is about, '' for all of them
    tab           the tab that the address names, else the first one
    id            the one thing in that tab, '' for none
    onopen        (number, project)   the sheet of a ticket
    onwork        begins new work

    nobody        there are no agents: what is about them says how to begin
    asks          Agenity is not set up (Begin says it)
-->
<script>
  import Board from '../components/board/BoardPage.svelte';
  import Home from '../components/home/HomePage.svelte';
  import Inbox from '../components/inbox/Inbox.svelte';
  import Library from '../components/library/LibraryPage.svelte';
  import Records from '../components/records/Records.svelte';
  import Rules from '../components/rules/Rules.svelte';
  import Team from '../components/team/Team.svelte';
  import { PLACES } from '../lib/address.js';
  import { itself } from '../lib/chats.svelte.js';
  import { here } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { project } from '../lib/project.svelte.js';
  import { newWork, showTicket } from './does.svelte.js';
  import Later from './Later.svelte';
  import MorePage from './MorePage.svelte';
  import Projects from './Projects.svelte';
  import Room from './Room.svelte';
  import Talk from './Talk.svelte';
  import Waits from './Waits.svelte';

  let { nobody = false, asks = $bindable(false), onstarted = () => {} } = $props();
  const PAGES = { home: Home, inbox: Inbox, chat: Talk, room: Room, board: Board, team: Team, library: Library, map: Library, projects: Projects, waits: Waits, rules: Rules, records: Records, more: MorePage };
  const place = $derived(here.under.place), begins = $derived(nobody && !itself() && ['home', 'inbox', 'chat', 'team', 'watch'].includes(place));
  const Shown = $derived(PAGES[place]);
  const its = $derived({ project: PLACES[place].one ? project.now : here.project, tab: here.tab, id: here.under.part });
  const onopen = (number, name) => showTicket(name || here.project || 'default', number);
</script>

{#if begins}<Later is="begin" sessions={live.sessions} {onstarted} bind:asks />
{:else if Shown}<Shown {...its} {onopen} onwork={newWork} />
{:else if place === 'watch'}<Later is="watch" {nobody} bind:asks {onstarted} />
{:else if place === 'agent'}<Later is="agent" />
{:else}{#key place}<Later is={place} {...its} {onopen} onwork={newWork} />{/key}{/if}
