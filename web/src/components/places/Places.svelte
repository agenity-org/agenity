<!-- Places: where the parts of the work run, and what holds for all of the agents there. -->
<script>
  import Page from '../../parts/Page.svelte';
  import { lastAgent } from '../../frame/last.svelte.js';
  import { to } from '../../lib/here.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { setupChanged } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import Set from '../settings/Set.svelte';
  import SetupPlaces from '../setup/SetupPlaces.svelte';
  import WsChecks from '../ws/WsChecks.svelte';
  import WsClusters from '../ws/WsClusters.svelte';
  import WsSkills from '../ws/WsSkills.svelte';
  import WsTeamText from '../ws/WsTeamText.svelte';
  import About from './About.svelte';
  import Agents from './Agents.svelte';
  let { tab = 'all', project = '', id = '' } = $props();
  const t = w.places, TABS = ['all', 'agents', 'skills', 'rules', 'about'].map((id) => ({ id, label: t.tabs[id], href: to('places', id) }));
  const team = $derived(project || (live.sessions.find((s) => s.name === lastAgent())?.team ?? ''));
  const whys = { agents: w.more.runtime.why, skills: w.more.skills.why, rules: w.more.rules.why, about: w.more.about.why }; // each tab says what it is about
  let parts = $state({});
  // What a link leads to comes into sight, also when what stands above it is still on its way and pushes it down.
  $effect(() => {
    const it = tab === 'all' && parts[id];
    if (!it) return;
    const show = () => it.scrollIntoView({ block: 'start' }), grows = new ResizeObserver(show), ends = () => { grows.disconnect(); clearTimeout(late); };
    for (const above of it.parentElement.children) grows.observe(above);
    const late = setTimeout(ends, 3000);
    window.addEventListener('wheel', ends, { once: true, passive: true }); window.addEventListener('touchmove', ends, { once: true, passive: true }); window.addEventListener('keydown', ends, { once: true });
    return () => { ends(); window.removeEventListener('wheel', ends); window.removeEventListener('touchmove', ends); window.removeEventListener('keydown', ends); };
  });
</script>

<Page title={t.title} why={whys[tab] ?? t.why} tabs={TABS} {tab} data-testid="places">
  {#if tab === 'agents'}<Agents />
  {:else if tab === 'skills'}<Set><WsSkills /></Set>
  {:else if tab === 'rules'}<Set><WsTeamText teams={live.teams} {team} /></Set>
  {:else if tab === 'about'}<About />
  {:else}
    <Set>
      <section class="part" aria-labelledby="places-agents"><h2 id="places-agents">{t.agents}</h2><SetupPlaces onchange={setupChanged} /></section>
      <section class="part" aria-labelledby="places-checks" bind:this={parts.checks}><WsChecks open={id === 'checks'} /></section>
      <section class="part" aria-labelledby="places-clusters" bind:this={parts.clusters}><WsClusters /></section>
    </Set>
  {/if}
</Page>
