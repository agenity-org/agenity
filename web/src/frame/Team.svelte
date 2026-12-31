<!--
  Team: who works, on what and whether it goes on; what the subscriptions still give, and where agents run. An agent is one row: who it is, what
  it is for in its project, how it stands and the ticket that it is on. A tap on it leads to its terminal, and one on the ticket to its sheet. What can be done with an agent or a team stands in its menu, the same as everywhere. Only where one stands still the way
  on stands in sight: to continue with another model.

    nobody, asks, onstarted   as at Home: without agents this page says how to begin
-->
<script>
  import { onMount } from 'svelte';
  import Icon from '../components/Icon.svelte';
  import Face from '../components/chat/Face.svelte';
  import Tries from '../components/Tries.svelte';
  import Bar from '../parts/Bar.svelte';
  import Button from '../parts/Button.svelte';
  import Row from '../parts/Row.svelte';
  import Rows from '../parts/Rows.svelte';
  import { doesNow, faceOf, forWhat, isWhat, placeOf } from '../lib/agent.js';
  import { agentHalt, clock, restOf } from '../lib/agentHalt.js';
  import { calledOf } from '../lib/chats.svelte.js';
  import { crewOf, followCrew, fullBoxes } from '../lib/crew.svelte.js';
  import { askOnto, canContinue } from '../lib/continue.svelte.js';
  import { stays, to } from '../lib/here.svelte.js';
  import { ITSELF, nowOf, onWhat, seenItself } from '../lib/itself.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { byProject, projectName } from '../lib/project.svelte.js';
  import { wayOn } from '../lib/rests.svelte.js';
  import { onBack } from '../lib/line.svelte.js';
  import { ask } from '../lib/setup.js';
  import { size } from '../lib/size.svelte.js';
  import { w } from '../words/index.js';
  import { agentMenu, addAgent, menuAt, teamMenu, ticketLink } from './does.svelte.js';
  import Head from './Head.svelte';
  import Later from './Later.svelte';

  let { nobody = false, asks = $bindable(false), onstarted = () => {} } = $props();
  const f = w.frame, SOME = 8; // with more agents than these there is a field to find one

  $effect(followCrew);
  let find = $state('');
  const itself = $derived(seenItself());
  const asked = $derived(find.trim().toLowerCase());
  const fits = (s) => !asked || [s.name, calledOf(s.name), forWhat(s), s.team, crewOf(s.name)?.ticket?.title].some((t) => (t || '').toLowerCase().includes(asked));
  const groups = $derived.by(() => {
    const by = new Map(live.teams.map((t) => [t.name || t, []]));
    for (const s of live.sessions) { const team = s.team || ''; if (!by.has(team)) by.set(team, []); if (fits(s)) by.get(team).push(s); }
    const last = (s) => (s.exited ? 1 : 0);
    return [...by].filter(([team, of]) => of.length || (!asked && team !== 'default'))
      .map(([team, of]) => ({ team, of: of.sort((a, b) => last(a) - last(b) || (a.name || '').localeCompare(b.name || '')) }))
      .sort((a, b) => byProject(a.team, b.team));
  });

  /** The way on for one that stands still. */
  const onOf = (s, now) => (restOf(s) ? wayOn([restOf(s)]) : (now.needs || agentHalt(s)) && canContinue(s) ? { says: f.continueWith, does: () => askOnto(s.name) } : null);

  // How full the subscriptions are, where agents may run, and which programs from elsewhere have announced themselves.
  let accounts = $state.raw(null), owners = $state.raw({}), lent = $state.raw({}), handOver = $state(true), places = $state.raw([]), peers = $state.raw([]);
  onMount(() => {
    const look = async () => {
      if (document.hidden) return;
      const [a, s, p] = await Promise.allSettled([ask('/claude-accounts'), ask('/setup'), ask('/peers')]);
      if (a.value) { accounts = a.value.accounts || []; owners = a.value.owners || {}; lent = a.value.lent || {}; handOver = a.value.hand_over !== false; } else accounts ??= [];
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

{#snippet card(name, face, what, does, needs, menu, onto, ticket, team, tries = [])}
  <li class="agent" data-testid={name === ITSELF ? 'agent-itself' : 'agent'} data-agent={name}>
    <div class="who">
      <Face chat={face} size={44} />
      <div class="words">
        <p><a class="whole" href={to('agent', name)} title={f.watch} oncontextmenu={(e) => menuAt(e, menu, name)}>{calledOf(name)}</a> <span class="what">{what}</span></p>
        <p class="now"><span class:needs>{does}</span>{#if ticket}{' '}<a class="ticket" {...ticketLink(ticket, team, name)} title={ticket.title}>{w.home.ticket(ticket.number)} {ticket.title}</a>{/if}</p>
        <Tries {tries} />
      </div>
      <button type="button" class="menu" aria-label={f.moreFor(calledOf(name, true))} title={f.moreFor(calledOf(name, true))} aria-haspopup="menu" onclick={(e) => menuAt(e, menu, name)}><Icon name="more" size={20} /></button>
    </div>
    {#if onto}<div class="acts"><Button onclick={onto.does}>{onto.says}</Button></div>{/if}
  </li>
{/snippet}

<div class="team" {@attach stays('team')}>
  <Head title={f.team}>
    {#snippet actions()}
      {#if live.sessions.length}{#if size.rail}<Button href={to('room')}>{f.room}</Button>{/if}<Button href={to('watch')}>{f.sideBySide}</Button>{/if}
    {/snippet}
  </Head>
  <div class="cols">
    <div class="agents">
      {#if itself}
        <ul>{@render card(ITSELF, itself, onWhat(itself), nowOf(itself), itself.state === 'off', agentMenu)}</ul>
      {/if}
      {#if nobody}
        <Later is="begin" sessions={live.sessions} {onstarted} bind:asks />
      {:else}
        {#if live.sessions.length > SOME || find}<input type="search" placeholder={f.filter} aria-label={f.filter} bind:value={find} />{/if}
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
                {@render card(s.name, faceOf(s), [isWhat(s), placeOf(s)].filter(Boolean).join(' · '), now.says, now.needs, agentMenu, onOf(s, now), crewOf(s.name)?.ticket, g.team, crewOf(s.name)?.tries)}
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
        {#if theirs.length}<Rows label={w.people.ofOthers}>{#each theirs as a (a.id)}<Row title={a.label} more={w.people.connectedBy(owners[a.id], lent[a.id])} />{/each}</Rows>{/if}
        <Button href={to('settings', 'accounts')}>{f.accounts}</Button>
      </section>
      {#if fullBoxes()}
        <section aria-labelledby="team-boxes" data-testid="team-boxes">
          <h2 id="team-boxes">{w.checks.boxes}</h2>
          <p>{[w.checks.full(fullBoxes()), fullBoxes().why, fullBoxes().help].filter(Boolean).join(' ')}</p>
          <Button href={to('settings', 'checks')}>{w.checks.toBoxes}</Button>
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
  </div>
</div>

<style>
  .team { flex: 1; min-height: 0; overflow-y: auto; container: team / inline-size; }
  .cols { display: grid; gap: var(--s6) 36px; padding: var(--s2) var(--side) var(--s6); }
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
  .agent { padding: var(--s2) 0; border-top: 1px solid var(--line); }
  .agents ul:first-child .agent { border-top: 0; }
  .who { position: relative; display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); }
  /* The link lies over the whole row, and above it only what leads elsewhere. */
  .whole { margin-inline-end: 4px; color: inherit; font-weight: var(--w-strong); text-decoration: none; }
  .whole::after { content: ''; position: absolute; inset: 0; }
  .whole:focus-visible { outline: 0; }
  .whole:focus-visible::after { outline: var(--size-ring) solid var(--ink); outline-offset: 2px; }
  @media (hover: hover) { .who:hover .whole { text-decoration: underline; text-underline-offset: 3px; } }
  .words { flex: 1; min-width: 0; display: grid; grid-template-columns: minmax(0, 1fr); gap: 1px; overflow-wrap: anywhere; }
  .words p { margin: 0; }
  .now { display: flex; flex-wrap: wrap; column-gap: var(--s3); }
  .ticket { position: relative; flex: 1 1 8rem; min-width: 0; margin-block: -12px; padding-block: 12px; overflow: hidden; color: inherit; text-overflow: ellipsis; text-underline-offset: 3px; white-space: nowrap; }
  .what, .now { color: var(--soft); font-size: var(--small); }
  .what { display: inline-block; } /* beside the name, or as a whole under it */
  .needs { color: var(--red); font-weight: var(--w-strong); }
  .menu { position: relative; flex: 0 0 auto; display: grid; place-items: center; width: var(--size-tap); height: var(--size-tap); padding: 0; border: 0; border-radius: 50%; background: none; color: var(--ink); cursor: pointer; }
  @media (hover: hover) { .menu:hover { background: var(--tint); } }
  .acts { margin: var(--s1) 0 var(--s2) calc(44px + var(--s3)); }
  input { box-sizing: border-box; width: 100%; min-height: var(--size-tap); margin-top: var(--s3); padding: 0 var(--s3); border: 1px solid var(--edge); border-radius: 0; background: var(--ground); color: var(--ink); font: inherit; }
</style>
