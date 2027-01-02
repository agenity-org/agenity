<!--
  Agents: all agents, also those that are stopped: on what and whether it goes on; what the subscriptions still give, and where agents run. Of one project, or of all of them. An agent is one row: who it is and what
  it is for in its project, and below that how it stands, its ticket and what it tries; what is cut stands whole in the title of the row and on the page of the agent. A tap on it leads to its terminal.
  Its ticket and what can be done with an agent or a team stand in its menu, the same as everywhere. Where one stands still the way on takes the place of that menu: to continue with another model.

    project   '' for all of them
    state     '' for all, 'now' who works, 'stopped' who is stopped
    onwork    begins new work
-->
<script>
  import { onMount } from 'svelte';
  import Icon from '../Icon.svelte';
  import Face from '../chat/Face.svelte';
  import { linesOf } from '../Tries.svelte';
  import Bar from '../../parts/Bar.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { doesNow, faceOf, forWhat, isWhat, placeOf } from '../../lib/agent.js';
  import { agentHalt, clock, restOf } from '../../lib/agentHalt.js';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { crewOf, fullBoxes } from '../../lib/crew.svelte.js';
  import { askOnto, canContinue } from '../../lib/continue.svelte.js';
  import { offers } from '../../lib/filter.svelte.js';
  import { here, to } from '../../lib/here.svelte.js';
  import { ITSELF, nowOf, onWhat, seenItself } from '../../lib/itself.svelte.js';
  import { isStopped } from '../../lib/lifecycle.js';
  import { live } from '../../lib/live.svelte.js';
  import { byProject, projectName } from '../../lib/project.svelte.js';
  import { wayOn } from '../../lib/rests.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import { agentMenu, addAgent, menuAt, teamMenu } from '../../frame/does.svelte.js';

  let { project = '', state: of = '', onwork = () => {} } = $props();
  const f = w.frame;

  offers(() => [{ id: 'q', label: f.filter, word: true }]);
  const itself = $derived(seenItself());
  const asked = $derived(here.asks.q.trim().toLowerCase());
  const isOff = (s) => !!(s.exited || isStopped(s));
  const fits = (s) => (of === 'now' ? !isOff(s) : of !== 'stopped' || isOff(s)) && inWords(s);
  const inWords = (s) => !asked || [s.name, calledOf(s.name), forWhat(s), s.team, crewOf(s.name)?.ticket?.title].some((t) => (t || '').toLowerCase().includes(asked));
  const groups = $derived.by(() => {
    const by = new Map(live.teams.map((t) => [t.name || t, []]));
    for (const s of live.sessions) { const team = s.team || ''; if (!by.has(team)) by.set(team, []); if (fits(s)) by.get(team).push(s); }
    const last = (s) => (s.exited ? 1 : 0);
    return [...by].filter(([team, of]) => (!project || (team || 'default') === project) && (of.length || (!asked && team !== 'default')))
      .map(([team, of]) => ({ team, of: of.sort((a, b) => last(a) - last(b) || (a.name || '').localeCompare(b.name || '')) }))
      .sort((a, b) => byProject(a.team, b.team));
  });

  /** The way on for one that stands still. */
  const onOf = (s, now) => (restOf(s) ? wayOn([restOf(s)]) : (now.needs || agentHalt(s)) && canContinue(s) ? { says: f.continueWith, does: () => askOnto(s.name) } : null);

  // How full the subscriptions are, where agents may run, and which programs from elsewhere have announced themselves.
  let accounts = $state.raw(null), owners = $state.raw({}), handOver = $state(true), places = $state.raw([]), peers = $state.raw([]);
  onMount(() => {
    const look = async () => {
      if (document.hidden) return;
      const [a, s, p] = await Promise.allSettled([ask('/claude-accounts'), ask('/setup'), ask('/peers')]);
      if (a.value) { accounts = a.value.accounts || []; owners = a.value.owners || {}; handOver = a.value.hand_over !== false; } else accounts ??= [];
      if (s.value) places = (s.value.places?.all || []).filter((x) => x.chosen);
      if (p.value) peers = p.value.peers || [];
    };
    look();
    const every = setInterval(look, 30_000), quiet = onBack(look);
    return () => { clearInterval(every); quiet(); };
  });
  const mine = $derived((accounts || []).filter((a) => !owners[a.id])), theirs = $derived((accounts || []).filter((a) => owners[a.id]));
  const fuller = (a) => ((a.week?.used ?? -1) > (a.five_hours?.used ?? -1) ? { ...a.week, of: f.week } : a.five_hours ? { ...a.five_hours, of: f.full } : null);
  const saysOf = (a, q) => [a.ended || a.barred ? f.signInEnded : '', q?.reset ? `${q.of}, ${f.freshAgain(clock(q.reset))}` : q?.of, a.agents?.length ? f.atWork(a.agents.map((name) => calledOf(name, true)).join(', ')) : ''].filter(Boolean).join(' · ');
</script>

{#snippet card(name, face, what, does, needs, menu, onto, ticket, tries = [])}
  {@const on = ticket ? `${w.home.ticket(ticket.number)} ${ticket.title}` : ''}{@const runs = linesOf(tries)}
  <svelte:element this={name === ITSELF ? 'div' : 'li'} class="agent" data-testid={name === ITSELF ? 'agent-itself' : 'agent'} data-agent={name}>
    <a class="whole" href={to('agents', 'terminal', name, {})} aria-label={calledOf(name)} aria-describedby="says-{name}" title={[`${calledOf(name)} · ${what}`, does, on, ...runs.map((one) => one.all)].filter(Boolean).join('\n')} oncontextmenu={(e) => menuAt(e, menu, name)}>
      <Face chat={face} size={36} />
      <span class="words" id="says-{name}">
        <span class="line"><b>{calledOf(name)}</b> <span class="what">{what}</span></span>
        <span class="line now"><span class:needs>{does}</span>{#if on}{' '}<span class="ticket">{on}</span>{/if}{#if runs.length}{' '}<span data-testid="tries">{runs.map((one) => one.says).join(' · ')}</span>{/if}</span>
      </span>
    </a>
    {#if onto}<Button onclick={onto.does}>{onto.says}</Button>
    {:else}<button type="button" class="menu" aria-label={f.moreFor(calledOf(name, true))} title={f.moreFor(calledOf(name, true))} aria-haspopup="menu" onclick={(e) => menuAt(e, menu, name)}><Icon name="more" size={20} /></button>{/if}
  </svelte:element>
{/snippet}

<div class="team"><div class="cols">
    <div class="agents">
      {#if itself}
        {@render card(ITSELF, itself, onWhat(itself), nowOf(itself), itself.state === 'off', agentMenu)}
      {/if}
      {#if live.none}
        <Empty title={f.noWork}>{f.noWorkWhy}{#snippet action()}<Button full onclick={onwork}>{f.newWork}</Button>{/snippet}</Empty>
      {:else if !live.known}<Waiting what={f.the.team} rows={4} />
      {:else}
        {#each groups as g (g.team)}
          <section aria-label={projectName(g.team)}>
            <div class="name">
              <h2>{projectName(g.team)}</h2>
              <Button sign="plus" label={f.addAgentTo(g.team)} onclick={() => addAgent(g.team)} />
              <button type="button" class="menu" aria-label={f.moreForTeam(g.team)} title={f.moreForTeam(g.team)} aria-haspopup="menu" onclick={(e) => menuAt(e, teamMenu, g.team)}><Icon name="more" size={20} /></button>
            </div>
            <ul>
              {#each g.of as s (s.name)}
                {@const now = doesNow(s, f)}
                {@render card(s.name, faceOf(s), [isWhat(s), placeOf(s)].filter(Boolean).join(' · '), now.says, now.needs, agentMenu, onOf(s, now), crewOf(s.name)?.ticket, crewOf(s.name)?.tries)}
              {:else}<li class="none">{f.nobody}</li>{/each}
            </ul>
          </section>
        {:else}{#if asked}<p class="none">{f.noMatch}</p>{/if}{/each}
      {/if}
    </div>
    <div class="means">
      <section aria-labelledby="team-subs">
        <h2 id="team-subs">{f.subscriptions}</h2>
        {#if mine.length}
          <p>{handOver && mine.length > 1 ? f.subscriptionsWhy : f.subscriptionsAlone}</p>
          {#each mine as a (a.id)}{@const q = fuller(a)}<Bar label={a.label} part={(q?.used ?? 0) / 100} says={q ? f.used(Math.round(q.used)) : f.notKnown} more={saysOf(a, q)} needs={!!(a.ended || a.barred)} />{/each}
        {:else if accounts}<p>{theirs.length ? w.people.noneOfYours : f.noSubscription}</p>{/if}
        {#if theirs.length}<Rows label={w.people.ofOthers}>{#each theirs as a (a.id)}<Row title={a.label} more={w.people.connectedBy(owners[a.id])} />{/each}</Rows>{/if}
        <Button href={to('me', 'accounts')}>{f.accounts}</Button>
      </section>
      {#if fullBoxes()}
        <section aria-labelledby="team-boxes" data-testid="team-boxes">
          <h2 id="team-boxes">{w.checks.boxes}</h2>
          <p>{[w.checks.full(fullBoxes()), fullBoxes().why, fullBoxes().help].filter(Boolean).join(' ')}</p>
          <Button href={to('connectors', 'job', 'checks')}>{w.checks.toBoxes}</Button>
        </section>
      {/if}
      {#if places.length}
        <section aria-labelledby="team-places">
          <h2 id="team-places">{f.whereItRuns}</h2>
          <Rows>{#each places as p (p.id)}<Row title={p.name} />{/each}</Rows>
        </section>
      {/if}
      {#if peers.length}
        <section aria-labelledby="team-peers">
          <h2 id="team-peers">{f.peers}</h2>
          <Rows>{#each peers as p (p.sid)}<Row title={p.name || p.sid} more={p.card?.url || p.url || ''} />{/each}</Rows>
        </section>
      {/if}
    </div>
</div></div>

<style>
  .team { container: team / inline-size; }
  .cols { display: grid; gap: var(--s6) 36px; }
  @container team (min-width: 680px) { .cols { grid-template-columns: minmax(0, 1.15fr) minmax(0, 1fr); align-items: start; } }
  h2 { margin: 0; font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); overflow-wrap: anywhere; }
  .means { display: grid; gap: var(--s6); }
  .means section { display: grid; gap: var(--s2); justify-items: stretch; }
  .means :global(.button) { justify-self: start; margin-top: var(--s2); }
  .means p, .none { margin: 0; color: var(--soft); font-size: var(--small); }
  ul { margin: 0; padding: 0; list-style: none; }
  .agents section { margin-top: var(--s5); }
  .agents section:first-child { margin-top: 0; }
  .name { display: flex; align-items: center; gap: var(--s1); }
  .name h2 { flex: 1; min-width: 0; font-size: var(--name); }
  .agent { display: flex; align-items: center; gap: var(--s2); border-top: 1px solid var(--line); }
  div.agent { border-top: 0; }
  .whole { flex: 1; min-width: 0; display: flex; align-items: center; gap: var(--s3); box-sizing: border-box; min-height: 52px; padding-block: var(--s1); color: inherit; text-decoration: none; }
  .whole:focus-visible { outline: var(--size-ring) solid var(--ink); outline-offset: -2px; }
  @media (hover: hover) { .whole:hover b { text-decoration: underline; text-underline-offset: 3px; } }
  .words { flex: 1; min-width: 0; display: grid; grid-template-columns: minmax(0, 1fr); gap: 1px; }
  .line { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .line b { margin-inline-end: 4px; font-weight: var(--w-strong); }
  .now > :global(* + *) { margin-inline-start: var(--s2); }
  .what, .now { color: var(--soft); font-size: var(--small); }
  .needs { color: var(--red); font-weight: var(--w-strong); }
  .menu { flex: 0 0 auto; display: grid; place-items: center; width: var(--size-tap); height: var(--size-tap); padding: 0; border: 0; border-radius: 50%; background: none; color: var(--ink); cursor: pointer; }
  @media (hover: hover) { .menu:hover { background: var(--tint); } }
</style>
