<!--
  ProjectPage: how far one project is, what is in work, who does what, the charts, and what it costs, one below the other.
  A project is a team of agents with its repository. Its board and its Team room are places of their own.

  Props:
    team              the project
    sessions          as the workspace told them last
    onpickagent(name) show this agent
    onticket(number)  show this ticket
-->
<script>
  import Lent from './Lent.svelte';
  import Raci from './Raci.svelte';
  import Hero from '../state/Hero.svelte';
  import Button from '../../parts/Button.svelte';
  import Charts from './Charts.svelte';
  import WsCosts from '../ws/WsCosts.svelte';
  import { ask } from '../../lib/setup.js';
  import { atWork } from '../../lib/lifecycle.js';
  import { calledBy, several } from '../../lib/people.svelte.js';
  import { costs } from '../../lib/progress.js';
  import { courseOf, follow } from '../../lib/courses.svelte.js';
  import { linesAt, momentAt, sinceWhen, ticketsAt } from '../../lib/course.js';
  import { isPast, seen } from '../../lib/moment.svelte.js';
  import { w as words } from '../../words/index.js';

  let { team, sessions = [], onpickagent = () => {}, onticket = () => {} } = $props();
  const w = words.state;

  // What an agent left undone after Agenity told it so.
  const UNDONE = { ticket: 'Work without a ticket', sent: 'Not sent yet', saved: 'Not saved yet' };
  let who = $state(null), data = $state(null), error = $state('');
  async function read(of) {
    const [a, b] = await Promise.allSettled([ask(`/teams/${encodeURIComponent(of)}/raci`), ask(`/teams/${encodeURIComponent(of)}/progress`)]);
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
    if (team !== shown) { who = null; data = null; shown = team; }
    read(team);
    const again = setInterval(() => read(team), 60_000);
    return () => clearInterval(again);
  });

  // What is counted comes from the course, for now and for each moment before (docs/adr/0037).
  $effect(() => follow(team));
  const course = $derived(courseOf(team)?.course), place = $derived(course ? momentAt(course, seen()) : -1);
  const plan = $derived(sessions.find((s) => s.name === who?.lead)?.plan);
  const c = $derived(data ? costs(data.agents, course ? linesAt(course, course.many - 1).proven : 0) : null);
  const undone = $derived((data?.undone || []).map((u) => UNDONE[u]).filter(Boolean).join(' · '));
  // The checks after each push: what waits and runs, then the newest of each branch.
  const CHECK = { waits: 'waits', runs: 'runs', green: 'green', red: 'red', broke: 'not checked' };
  const checks = $derived.by(() => {
    const seen = new Set(), all = (data?.checks?.rounds || []).filter((r) => r.state !== 'ended');
    return all.filter((r) => ['waits', 'runs'].includes(r.state) || (!seen.has(r.branch) && seen.add(r.branch))).slice(0, 8);
  });
  const mute = $derived(Object.values(data?.checks?.mute || {})[0] || '');
  let logs = $state({});
  async function log(id) {
    try { logs[id] = (await ask(`/rounds/${id}/log`)).log; } catch (e) { logs[id] = e.message; }
  }
  const works = $derived(place < 0 ? [] : ticketsAt(course, place).filter((t) => t.place === 'work'));
  const busy = $derived(sessions.filter((s) => atWork(s) && who?.who.some((w) => w.name === s.name)).length);
</script>

{#snippet inWork(none)}
  <ul class="works">
    {#each works.slice(0, 8) as t (t.number)}<li>{#if t.url}<a href={t.url} target="_blank" rel="noopener noreferrer">#{t.number}</a>{:else}#{t.number}{/if} {t.title} · {w.size(t)} <span>{w.since(t.name, (seen() || Date.now()) - sinceWhen(course, t, place))}</span></li>{:else}{#if none}<li>{none}</li>{/if}{/each}
    {#if works.length > 8}<li>{w.others(works.length - 8)}</li>{/if}
  </ul>
{/snippet}

<div class="project" data-testid="project-page">
  <Hero {team} {onticket} />
  <div class="body">
    {#if error}<p class="bad" role="alert">{error}</p>{/if}
  {#if isPast()}
    <h3>{w.inWorkThen}</h3>
    {@render inWork(w.nobody)}
  {:else if who}
    {#if who.goal}<p class="goal">{who.goal}</p>{/if}
    {#if several() && plan?.state === 'approved' && plan.yes}<p class="hint yes" data-testid="whose-yes">{words.people.saidYes(calledBy(plan.by), plan.at)}</p>{/if}
    <dl>
      <div><dt>Agents at work</dt><dd>{busy} of {who.who.length - 1}</dd></div>
      <div><dt>Paid so far</dt><dd>{c ? `$${c.paid.toFixed(2)}` : '…'}</dd></div>
    </dl>
    {#if several()}<Lent {team} />{/if}
    {#if undone}<p class="undone">{undone}</p>{/if}
    {#if works.length}
      <h3>{w.inWorkNow}</h3>
      {@render inWork('')}
    {/if}
    {#if checks.length || data?.checks?.off}
      <h3>Checks after each push</h3>
      {#if data.checks.off}<p class="hint">{data.checks.off}</p>{/if}
      {#if mute}<p class="hint">No result stands at your Git server: {mute}</p>{/if}
      {#if checks.length && data.checks.open?.length}<p class="hint">The code of a check runs on this computer, and here it is not kept from: {data.checks.open.join(', ')}.</p>{/if}
      <ul class="works checks" data-testid="checks">
        {#each checks as r (r.id)}
          <li>
            <b class={r.state}>{CHECK[r.state]}</b> {r.branch} <span class="hint">{r.commit.slice(0, 8)}, {r.agent}{#each r.tickets || [] as t (t)}, #{t}{/each}</span>
            {#if r.state === 'runs'}<div class="hint">{r.step}</div>
            {:else if r.state === 'red'}
              <div>{r.step}: <code>{r.first_error || r.words}</code></div>
              <details ontoggle={(e) => e.currentTarget.open && !logs[r.id] && log(r.id)}><summary>The log</summary><pre>{logs[r.id] ?? 'Loading…'}</pre></details>
            {:else if r.state !== 'waits'}<div class="hint">{r.words || (r.no_walk ? 'setup and check passed, and there is no walk yet' : 'setup, check and walk passed')}</div>{/if}
          </li>
        {/each}
      </ul>
    {/if}
    <div class="line"><h3>Who does what <span>(RACI)</span></h3>{#if who.lead}<Button onclick={() => onpickagent(who.lead)}>Show {who.lead}</Button>{/if}</div>
    {#if who.rows.length}<Raci matrix={who} />{:else}<p class="hint">Nobody here has a role yet. The Tech Lead of a project carries all of them until it gives some away.</p>{/if}
  {:else if !error}<p role="status">Loading…</p>{/if}
    <section aria-label="Charts"><Charts {team} agents={data?.agents ?? []} /></section>
    <section aria-label="Costs"><WsCosts only={who ? who.who.map((w) => w.name) : []} /></section>
  </div>
</div>

<style>
  .body { max-width: 64rem; padding: var(--s5) var(--side) var(--s6); }
  section { margin-top: var(--s6); }
  .goal { margin: 0 0 1rem; font-size: 1.05rem; line-height: 1.5; overflow-wrap: anywhere; }
  .line { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s2); margin: var(--s5) 0 var(--s2); }
  .line h3 { margin: 0; }
  h3 { margin: var(--s5) 0 var(--s2); font-size: var(--name); font-weight: var(--w-head); }
  dl { display: grid; grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr)); gap: 0.7rem; margin: 0; }
  dl div { display: flex; flex-direction: column-reverse; justify-content: flex-end; padding: 0.7rem 0.9rem; background: var(--tint); }
  dt { font-size: 0.82rem; color: var(--calm-fg-muted); }
  dd { margin: 0; font-size: 1.35rem; font-weight: 600; }
  .undone { margin: 0.8rem 0 0; }
  .yes { margin: 0 0 1rem; }
  .works { margin: 0; padding: 0; list-style: none; }
  .works li { padding: 0.35rem 0; border-bottom: 1px solid var(--calm-border); overflow-wrap: anywhere; }
  .works a { color: inherit; }
  .checks b { display: inline-block; min-width: 3.2rem; }
  .checks b.red { color: var(--calm-danger-text); }
  .checks code { overflow-wrap: anywhere; }
  .checks summary { cursor: pointer; padding: 0.3rem 0; }
  .checks pre { max-height: 24rem; overflow: auto; margin: 0.3rem 0; padding: 0.6rem; background: var(--tint); font: var(--small) var(--code); }
  .works span { color: var(--calm-fg-muted); }
  .hint { color: var(--calm-fg-muted); }
  .bad { color: var(--calm-danger-text); }
  h3 span { font-weight: 400; font-size: 0.85rem; color: var(--calm-fg-muted); }
</style>
