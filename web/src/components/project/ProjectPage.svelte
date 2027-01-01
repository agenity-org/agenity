<!--
  ProjectPage: the state of one project: how far it is, the answers to what a person asks of it, who leads it, and
  what is left of the subscriptions, one below the other. A project is a team of agents with its repository. Who does what stands on the page Rules.

  Props:
    team              the project
    part              'progress', 'quality' or 'cost': the tab of Home that it stands in; '' for all of it, with how far it is above
    sessions          as the workspace told them last
    onpickagent(name) show this agent
    onticket(number)  show this ticket
-->
<script>
  import Faces from './Faces.svelte';

  import Checks from './Checks.svelte';
  import Hero from '../state/Hero.svelte';
  import Questions from '../state/Questions.svelte';
  import Rests from '../state/Rests.svelte';
  import Button from '../../parts/Button.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import WsCosts from '../ws/WsCosts.svelte';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { known } from '../../lib/kept.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { restOf } from '../../lib/agentHalt.js';
  import { atWork } from '../../lib/lifecycle.js';
  import { calledBy, several } from '../../lib/people.svelte.js';
  import { go, to } from '../../lib/here.svelte.js';
  import { isPast } from '../../lib/moment.svelte.js';
  import { inIt, looksIn } from '../../lib/rights.svelte.js';
  import { w as words } from '../../words/index.js';

  let { team, part = '', sessions = [], onpickagent = () => {}, onticket = () => {} } = $props();

  // What an agent left undone after Agenity told it so.
  const p = words.more.project;
  let who = $state(null), data = $state(null), error = $state('');
  const at = (of, what) => `/teams/${encodeURIComponent(of)}/${what}`;
  async function read(of) {
    const [a, b] = await Promise.allSettled([ask(at(of, 'raci')), ask(at(of, 'progress'))]);
    if (of !== team) return; // another one is shown by now
    if (a.status === 'fulfilled') who = a.value;
    if (b.status === 'fulfilled') data = b.value;
    error = a.reason?.message || b.reason?.message || '';
  }
  // Again when somebody comes, goes or gets another role, and every minute for the tickets.
  const signs = $derived(sessions.filter((s) => s.team === team).map((s) => [s.name, s.model, s.exited, ...(s.carries || [])].join()).join('|'));
  let shown = '';
  $effect(() => {
    signs;
    if (!team) return;
    if (team !== shown) { who = known(at(team, 'raci'))?.value ?? null; data = known(at(team, 'progress'))?.value ?? null; error = ''; shown = team; }
    read(team);
    const again = setInterval(() => read(team), 60_000);
    return () => clearInterval(again);
  });
  $effect(() => onBack(() => read(team)));

  const all = $derived(!part || part === 'progress'); // who does what stands with how far it is
  const plan = $derived(sessions.find((s) => s.name === who?.lead)?.plan);
  const undone = $derived((data?.undone || []).map((u) => p.undone[u]).filter(Boolean).join(' · '));
  const rests = $derived(sessions.filter((s) => s.team === team).map(restOf).filter(Boolean));
  const busy = $derived(sessions.filter((s) => atWork(s) && who?.who.some((w) => w.name === s.name)).length);
</script>

<div class="project" data-testid="project-page">
  {#if !part}<Hero {team} {onticket} />{/if}
  <div class="body" class:within={!!part}>
    {#if !part && (inIt(team).length || looksIn(team))}
      <div class="in">
        <Faces people={inIt(team)} onclick={isPast() ? undefined : () => go(to('people', '', '', { project: team }))} />
        {#if looksIn(team)}<p class="hint" role="status">{words.people.inProject.until}</p>{/if}
      </div>
    {/if}
    {#if error && !isPast()}<Trouble title={words.state.whoFailed} why={error} onagain={() => read(team)} />{/if}
    {#if undone && all && !isPast()}<p class="undone">{undone}</p>{/if}
    {#if rests.length && !part && !isPast()}<div class="rest"><Rests {rests} /></div>{/if}
    <Questions {team} {part} {onticket} onagent={onpickagent} agents={data?.agents}>{#snippet checks()}<Checks checks={data?.checks} onchange={() => read(team)} />{/snippet}</Questions>
    {#if isPast() || !all}<!-- what the agents do has no past -->
    {:else if who}
      <section data-testid="who">
        <div class="line"><h3>{p.who}</h3><div class="leads"><Button href={to('rules', '', '', { project: team })}>{p.rules}</Button>{#if who.lead}<Button onclick={() => onpickagent(who.lead)}>{words.state.show(calledOf(who.lead))}</Button>{/if}</div></div>
        {#if who.goal}<p class="goal">{who.goal}</p>{/if}
        {#if several() && plan?.state === 'approved' && plan.yes}<p class="hint yes" data-testid="whose-yes">{words.people.saidYes(calledBy(plan.by), plan.at)}</p>{/if}
        <p>{words.state.atWork(busy, who.who.length - 1)}</p>

      </section>
    {:else if !error}<section><Waiting what={words.state.whoWhat} /></section>{/if}
    {#if !isPast() && (!part || part === 'cost')}<section aria-label={p.costs}><WsCosts only={who ? who.who.map((w) => w.name) : []} /></section>{/if}
  </div>
</div>

<style>
  .body { max-width: 64rem; padding: var(--s5) var(--side) var(--s6); }
  .within { padding-block: 0; padding-inline: 0; }
  section { padding: var(--s5) 0; border-top: 1px solid var(--line); }
  p { margin: 0 0 var(--s3); max-width: 64ch; }
  .goal { margin: 0 0 var(--s1); overflow-wrap: anywhere; }
  .line { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s2); margin: 0 0 var(--s2); }
  .leads { display: flex; flex-wrap: wrap; gap: var(--s2); }
  h3 { margin: 0; font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); }
  h3 span { font-weight: var(--w-text); font-size: var(--small); color: var(--soft); }
  .undone { font-weight: var(--w-strong); }
  .hint { color: var(--soft); }
  .rest { margin-bottom: var(--s5); }
  .in { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--s4); margin-bottom: var(--s3); }
  .in p { margin: 0; }
</style>
