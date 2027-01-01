<!--
  Team (docs/adr/0069): everybody who works for this person, whatever program they are. Who runs at this moment, with what they do; all agents with
  their subscriptions; what comes by the clock, with an event, or belongs to others; and the finished ones. One of them opens beside its list and is
  the same page while it works and after its end.

    project   '' for all of them
    tab       now, agents, scheduled, events, kagent, finished
    id        the one that is open
    onwork    begins new work
-->
<script>
  import Page from '../../parts/Page.svelte';
  import Button from '../../parts/Button.svelte';
  import Switch from '../../parts/Switch.svelte';
  import { followCrew } from '../../lib/crew.svelte.js';
  import { go, to } from '../../lib/here.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { mayIn } from '../../lib/rights.svelte.js';
  import { size } from '../../lib/size.svelte.js';
  import { w } from '../../words/index.js';
  import Agents from './Agents.svelte';
  import AtWork from './AtWork.svelte';
  import Automations from './Automations.svelte';
  import Finished from './Finished.svelte';
  import NewAgent from './NewAgent.svelte';
  import One from './One.svelte';
  import OneAutomation from './OneAutomation.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { automations, followAutomations, shows, tabOf, whoRuns } from './team.svelte.js';
  import { hows, tabsOf } from './tabs.js';

  let { project = '', tab = 'now', id = '', onwork = () => {} } = $props();
  const t = w.team, comes = $derived(['scheduled', 'events', 'kagent'].includes(tab));
  $effect(followCrew);
  $effect(() => followAutomations(project));

  const { all: agents, run, runs, count } = $derived(whoRuns(project));

  // Who sees them as terminals is led there, each time they come to Team.
  $effect(() => { if (tab === 'now' && !id && shows.how === 'terminals') go(to('watch'), { replace: true }); });
  const chooses = (how) => { shows.how = how; if (how === 'terminals') go(to('watch')); };

  let makes = $state(null); // { kind, of }
  const onnew = () => (makes = { kind: comes ? tab : '' });
  const one = $derived(comes && id ? automations.one(id) : null);
  function made(is) {
    makes = null;
    const it = is && automations.one(is);
    if (it) go(to('team', tabOf(it), it.id));
  }
</script>

{#snippet actions()}
  {#if size.beside && !comes && tab !== 'finished' && !live.none}<Button href={to('room')}>{w.frame.room}</Button>{/if}
  {#if mayIn(project, 'work.order')}<Button full sign="plus" onclick={onnew}>{t.new}</Button>{/if}
{/snippet}
{#snippet strip()}
  {#if tab === 'now'}
    <div class="how"><p role="status">{count ? t.running(count, agents.length + runs.length) : ''}</p><Switch label={t.shown} options={hows} value={shows.how} onchange={chooses} data-testid="team-shows" /></div>
  {/if}
{/snippet}

<Page title={t.title} why={t.whys[tab] ?? t.why} tabs={tabsOf(count)} {tab} {actions} {strip} data-testid="team">
  {#if tab === 'agents'}<Agents {project} {onwork} />
  {:else if comes}<Automations {tab} {id} />
  {:else if tab === 'finished'}<Finished {project} {id} />
  {:else if !live.known}<Waiting what={w.frame.the.team} rows={4} />
  {:else if live.none && !runs.length}<Agents {project} {onwork} />
  {:else}<AtWork agents={run} {runs} stopped={agents.length - run.length} list={shows.how === 'list'} {id} />{/if}
  {#if id && comes}{#if automations.all}<OneAutomation of={one} onedit={() => (makes = { of: one })} onclose={() => go(to('team', tab))} />{/if}
  {:else if id}<One {id} {tab} onclose={() => go(to('team', tab))} />{/if}
</Page>
{#if makes}<NewAgent {...makes} {project} onclose={made} />{/if}

<style>
  .how { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s2) var(--s4); }
  p { margin: 0; color: var(--soft); font-size: var(--small); }
</style>
