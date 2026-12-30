<!--
  ProjectPage: one project on one page. Who does what, the board, the charts, what the agents
  say to each other, and what it costs. A project is a team of agents with its repository.

  Props:
    sessions, teams   as the workspace told them last
    onpickagent(name) show this agent
-->
<script>
  import Lent from './Lent.svelte';
  import Raci from './Raci.svelte';
  import Hero from '../state/Hero.svelte';
  import Charts from './Charts.svelte';
  import Board from '../board/Board.svelte';
  import { openTicket } from '../../lib/ticket.svelte.js';
  import TeamTranscript from '../TeamTranscript.svelte';
  import Library from '../library/Library.svelte';
  import WsCosts from '../ws/WsCosts.svelte';
  import { ask } from '../../lib/setup.js';
  import { projectsOf } from '../../lib/home.svelte.js';
  import { atWork } from '../../lib/lifecycle.js';
  import { calledBy, several } from '../../lib/people.svelte.js';
  import { costs } from '../../lib/progress.js';
  import { courseOf, follow } from '../../lib/courses.svelte.js';
  import { linesAt, momentAt, sinceWhen, ticketsAt } from '../../lib/course.js';
  import { isPast, seen } from '../../lib/moment.svelte.js';
  import { want } from '../../lib/work.svelte.js';
  import { w as words } from '../../words/index.js';

  let { sessions = [], teams = [], onpickagent = () => {} } = $props();
  const w = words.state;

  const PARTS = [['overview', 'Overview'], ['board', 'Board'], ['charts', 'Charts'], ['library', 'Library'], ['room', 'Team room'], ['costs', 'Costs']];
  // What an agent left undone after Agenity told it so.
  const UNDONE = { ticket: 'Work without a ticket', sent: 'Not sent yet', saved: 'Not saved yet' };
  const KEY = 'project-page';
  const kept = (() => { try { return JSON.parse(localStorage.getItem(KEY)) || {}; } catch { return {}; } })();
  let part = $state(PARTS.some(([id]) => id === kept.part) ? kept.part : 'overview');
  let chosen = $state(kept.team || '');
  $effect(() => { try { localStorage.setItem(KEY, JSON.stringify({ part, team: chosen })); } catch {} });

  const all = $derived(projectsOf(sessions));
  const team = $derived(all.includes(chosen) ? chosen : all[0] || '');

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
  function shows(number) { if (!isPast()) return openTicket({ project: team, number }); part = 'board'; want({ agent: first?.name, repo: first?.repo_url, ticket: number }); }
  const busy = $derived(sessions.filter((s) => atWork(s) && who?.who.some((w) => w.name === s.name)).length);
  const lead = $derived(sessions.find((s) => s.name === who?.lead));
  const first = $derived(lead || sessions.find((s) => s.team === team && s.repo_url));

  function move(e) {
    const by = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
    if (!by) return;
    e.preventDefault();
    const n = (PARTS.findIndex(([id]) => id === part) + by + PARTS.length) % PARTS.length;
    part = PARTS[n][0];
    e.currentTarget.children[n].focus();
  }
</script>

{#snippet inWork(none)}
  <ul class="works">
    {#each works.slice(0, 8) as t (t.number)}<li>{#if t.url}<a href={t.url} target="_blank" rel="noopener noreferrer">#{t.number}</a>{:else}#{t.number}{/if} {t.title} · {w.size(t)} <span>{w.since(t.name, (seen() || Date.now()) - sinceWhen(course, t, place))}</span></li>{:else}{#if none}<li>{none}</li>{/if}{/each}
    {#if works.length > 8}<li>{w.others(works.length - 8)}</li>{/if}
  </ul>
{/snippet}

<div class="project" data-testid="project-page">
  {#if team}
    <header>
      {#if all.length > 1}
        <select aria-label="Project" value={team} onchange={(e) => (chosen = e.currentTarget.value)}>{#each all as t (t)}<option>{t}</option>{/each}</select>
      {:else}<h2>{team}</h2>{/if}
      <div class="parts" role="tablist" aria-label="Parts of the project" tabindex="-1" onkeydown={move}>
        {#each PARTS as [id, name] (id)}
          <button role="tab" id={`part-${id}`} aria-selected={part === id} aria-controls="project-part" tabindex={part === id ? 0 : -1} onclick={() => (part = id)}>{name}</button>
        {/each}
      </div>
    </header>
    <div class="body" class:full={['board', 'library', 'room'].includes(part)} id="project-part" role="tabpanel" aria-labelledby={`part-${part}`} tabindex="-1">
      {#if error}<p class="bad" role="alert">{error}</p>{/if}
      {#if part === 'overview'}
        {#key team}<div class="head"><Hero {team} onticket={shows} /></div>{/key}
        {#if isPast()}
          <h3>{w.inWorkThen}</h3>
          {@render inWork(w.nobody)}
        {:else if who}
          {#if who.goal}<p class="goal">{who.goal}</p>{/if}
          {#if several() && lead?.plan?.state === 'approved' && lead.plan.yes}<p class="yes" data-testid="whose-yes">{calledBy(lead.plan.by)} said yes to the plan{lead.plan.at ? ` on ${new Date(lead.plan.at).toLocaleString([], { day: 'numeric', month: 'long', hour: '2-digit', minute: '2-digit' })}` : ''}.</p>{/if}
          <dl>
            <div><dt>Agents at work</dt><dd>{busy} of {who.who.length - 1}</dd></div>
            <div><dt>Paid so far</dt><dd>{c ? `$${c.paid.toFixed(2)}` : '…'}</dd></div>
          </dl>
          {#if several()}{#key team}<Lent {team} />{/key}{/if}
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
          <div class="line"><h3>Who does what <span>(RACI)</span></h3>{#if who.lead}<button class="to" onclick={() => onpickagent(who.lead)}>Show {who.lead}</button>{/if}</div>
          {#if who.rows.length}<Raci matrix={who} />{:else}<p class="hint">Nobody here has a role yet. The Tech Lead of a project carries all of them until it gives some away.</p>{/if}
        {:else if !error}<p role="status">Loading…</p>{/if}
      {:else if part === 'board'}
        {#if first?.repo_url}<Board repo={first.repo_url} project={team} title="" onopen={(card) => openTicket({ project: team, number: card.number }, card.title)} />{:else}<p class="hint pad">This project is not on GitHub, GitLab or another Git server, so it has no board.</p>{/if}
      {:else if part === 'charts'}
        <Charts {team} agents={data?.agents ?? []} />
      {:else if part === 'library'}
        {#key team}<Library {team} />{/key}
      {:else if part === 'room'}
        {#key team}<TeamTranscript {team} known={teams} {sessions} />{/key}
      {:else}
        <WsCosts only={who ? who.who.map((w) => w.name) : []} />
      {/if}
    </div>
  {:else}
    <p class="hint pad">There is no project yet. Give a lead a goal, and it stands here with who does what, its board and its charts.</p>
  {/if}
</div>

<style>
  .project { display: flex; flex-direction: column; height: 100%; min-height: 0; background: var(--calm-surface); color: var(--calm-fg); }
  header { flex: 0 0 auto; display: flex; flex-wrap: wrap; align-items: center; gap: 0.3rem 1.2rem; padding: 0.5rem 1rem 0; border-bottom: 1px solid var(--calm-border); background: var(--calm-surface); }
  h2 { margin: 0; font-size: 1.05rem; overflow-wrap: anywhere; }
  select { font: inherit; font-weight: 600; max-width: 16rem; min-height: 2.2rem; padding: 0.2rem 0.5rem; color: var(--calm-fg); background: var(--calm-surface); border: 1px solid var(--calm-border-strong); border-radius: 8px; }
  .parts { display: flex; overflow-x: auto; scrollbar-width: none; }
  .parts button { flex: 0 0 auto; min-height: 44px; padding: 0 0.8rem; font: inherit; font-size: 0.9rem; cursor: pointer; color: var(--calm-fg-muted); background: none; border: 0; border-bottom: 2px solid transparent; }
  .parts button[aria-selected='true'] { color: var(--calm-fg); font-weight: 600; border-bottom-color: var(--calm-accent); }
  .parts button:focus-visible { outline: 2px solid var(--calm-accent); outline-offset: -3px; border-radius: 6px; }
  .body { flex: 1 1 auto; min-height: 0; overflow: auto; padding: 1.1rem max(1rem, calc((100% - 64rem) / 2)) 2rem; }
  .body.full { padding: 0; }
  .head { margin: -1.1rem min(-1rem, calc((100% - 64rem) / -2)) 1.2rem; }
  .goal { margin: 0 0 1rem; font-size: 1.05rem; line-height: 1.5; overflow-wrap: anywhere; }
  .line { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 0.5rem; }
  h3 { margin: 1.4rem 0 0.6rem; font-size: 1rem; }
  .to { font: inherit; font-size: 0.85rem; cursor: pointer; min-height: 2.2rem; padding: 0 0.8rem; color: var(--calm-fg); background: var(--calm-surface); border: 1px solid var(--calm-border-strong); border-radius: 8px; }
  dl { display: grid; grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr)); gap: 0.7rem; margin: 0; }
  dl div { display: flex; flex-direction: column-reverse; justify-content: flex-end; padding: 0.7rem 0.9rem; border: 1px solid var(--calm-border); border-radius: 10px; background: var(--calm-surface); }
  dt { font-size: 0.82rem; color: var(--calm-fg-muted); }
  dd { margin: 0; font-size: 1.35rem; font-weight: 600; }
  .undone { margin: 0.8rem 0 0; }
  .yes { margin: 0 0 1rem; font-size: 0.86rem; color: var(--calm-fg-muted); }
  .works { margin: 0; padding: 0; list-style: none; }
  .works li { padding: 0.35rem 0; border-bottom: 1px solid var(--calm-border); overflow-wrap: anywhere; }
  .works a { color: inherit; }
  .checks b { display: inline-block; min-width: 3.2rem; }
  .checks b.red { color: var(--calm-danger-text); }
  .checks code { overflow-wrap: anywhere; }
  .checks summary { cursor: pointer; padding: 0.3rem 0; }
  .checks pre { max-height: 24rem; overflow: auto; margin: 0.3rem 0; padding: 0.6rem; border: 1px solid var(--calm-border); border-radius: 8px; font-size: 0.8rem; }
  .works span { color: var(--calm-fg-muted); }
  .hint { color: var(--calm-fg-muted); }
  .pad { padding: 1.5rem; margin: 0; }
  .bad { color: var(--calm-danger-text); }
  h3 span { font-weight: 400; font-size: 0.85rem; color: var(--calm-fg-muted); }
</style>
