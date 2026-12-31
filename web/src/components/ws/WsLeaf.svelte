<!--
  WsLeaf: one pane of a view. What it shows is its `widget` (see WIDGETS in layoutWs.js). A pane that is alone has no
  head of its own; beside others it has its name, for terminals the agent, and a menu (another content, split,
  collapse, maximize, close), which also opens with a right click on the head.
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Menu from '../../parts/Menu.svelte';
  import { w } from '../../words/index.js';
  import Board from '../board/Board.svelte';
  import OneMoment from '../state/OneMoment.svelte';
  import { nameOf } from '../../lib/board.svelte.js';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { byProject, projectName } from '../../lib/project.svelte.js';
  import { openTicket } from '../../lib/ticket.svelte.js';
  import WidgetMCPLog from '../v08/widgets/WidgetMCPLog.svelte';
  import TeamTranscript from '../TeamTranscript.svelte';
  import Chat from '../chat/Chat.svelte';
  import { agentHalt } from '../../lib/agentHalt.js';
  import { needsYou } from '../../lib/chats.svelte.js';
  import WsChanges from './WsChanges.svelte';
  import Home from '../../frame/Home.svelte';
  import State from '../../frame/State.svelte';
  import { faceOf, isWhat, placeOf, statusLabel } from '../../lib/agent.js';
  import { followCrew } from '../../lib/crew.svelte.js';
  import CalmInspector from '../calm/CalmInspector.svelte';
  import Icon from '../Icon.svelte';
  import Face from '../chat/Face.svelte';
  import WsItself from './WsItself.svelte';
  import WsItselfWork from './WsItselfWork.svelte';
  import WsAgentWork from './WsAgentWork.svelte';
  import WsItselfDetails from './WsItselfDetails.svelte';
  import { isItself, seenItself } from '../../lib/itself.svelte.js';
  import { stepOf } from '../../lib/continue.svelte.js';
  import { PANE_TYPES, paneMeta } from './layoutWs.js';

  const a = w.agent;
  let {
    node,
    sessions = [],
    teams = [],
    events = [],
    focusedSession = null,
    selectedAgent = '',
    refused = '',             // why the page is, and what to do
    focused = false,
    canClose = true,
    onfocus = () => {},
    onsetagent = () => {},
    onsetwidget = () => {},
    onctxmenu = () => {},      // (clientX, clientY) → root opens the pane menu
    onpickagent = () => {},    // Sessions pane: click row → focus terminal
    onopenagentnew = () => {}, // Sessions pane: + → open in new pane
    onagentctxmenu = () => {}, // Sessions pane: right-click agent → menu
    onteamctxmenu = () => {},  // Sessions pane: right-click team → menu
  } = $props();

  // What the pane shows and which agent: a menu each, under the button that opens it.
  let menu = $state(null); // { of: 'widget' | 'agent', at }
  function opens(e, of) {
    e.stopPropagation();
    const r = e.currentTarget.getBoundingClientRect();
    menu = { of, at: { x: r.left, y: r.bottom + 4 } };
  }

  // Agenity itself has a screen to look at, and changes no files.
  let agentOptions = $derived([
    ...(node.widget === 'terminal' && seenItself() ? [seenItself()] : []),
    ...[...sessions].sort((a, b) => {
      const al = a.exited ? 1 : 0, bl = b.exited ? 1 : 0;
      if (al !== bl) return al - bl;
      return (a.name || '').localeCompare(b.name || '');
    }),
  ]);

  // The changes are those of the agent that the person looked at last, in any tab.
  let boundName = $derived(node.widget !== 'changes' ? node.config?.agent || '' : isItself(selectedAgent) ? '' : selectedAgent);
  let boundSession = $derived((isItself(boundName) ? seenItself() : sessions.find((s) => s.name === boundName)) || null);
  let cur = $derived(paneMeta(node.widget));

  // Pick a repo-bearing agent for a kanban pane when none bound.
  const hasRepo = (s) => !!(s?.repo_url || s?.github_url);
  let kanbanAgent = $derived(
    (hasRepo(boundSession) ? boundSession : null) ||
    (hasRepo(focusedSession) ? focusedSession : null) ||
    (sessions || []).find((s) => hasRepo(s) && !s.exited) ||
    focusedSession || boundSession || null
  );

  // menuAt opens the menu of the right click under a "⋯" button.
  function menuAt(e, open, name) {
    e.stopPropagation();
    const r = e.currentTarget.getBoundingClientRect();
    open(name, r.left, r.bottom);
  }

  // Only a source of models with a price is counted. See the daemon's model gateway.
  function costOf(s) {
    const used = (s?.spent?.usd ?? 0) + (s?.spent_below?.usd ?? 0);
    const most = s?.stat_sheet?.token_budget_usd;
    return used ? a.costs(used, most) : '';
  }
  // "Limit reached" on a small sign; when it ends stands in its title.
  const statusText = (s) => (s?.itself ? { off: a.cannotAnswer, starts: a.starting }[s.state] ?? a.is.live : agentHalt(s).split(',')[0] || (a.is[statusLabel(s)] ?? statusLabel(s)));
  function fmtTime(t) { if (!t) return ''; try { return new Date(t).toLocaleTimeString(); } catch { return String(t); } }

  // ---------------- Events pane (the LIVE event stream) ----------------
  // Distinct from the MCP Log pane: Events shows the WHOLE runtime event
  // stream (every kind, every actor) the dashboard already polls + streams,
  // newest first; MCP Log (WidgetMCPLog) filters that same stream down to
  // MCP-call audit kinds. Operator can grep by kind / actor / body.
  let evQuery = $state('');
  let eventFeed = $derived.by(() => {
    const f = (evQuery || '').trim().toLowerCase();
    return (events || [])
      .filter((e) => !f || [e.kind, e.actor, e.by, e.body].filter(Boolean).join(' ').toLowerCase().includes(f))
      .slice(-300)
      .reverse();
  });

  // ---------------- Sessions pane (replaces the old roster) ----------------
  let sQuery = $state('');

  // Build team → [session] groups (same shape as the former roster).
  let sessionGroups = $derived.by(() => {
    const q = sQuery.trim().toLowerCase();
    const match = (s) => !q || [s.name, calledOf(s.name)].some((n) => (n || '').toLowerCase().includes(q)) || isWhat(s).toLowerCase().includes(q);
    const byTeam = new Map();
    for (const tn of teams.map((t) => t.name || t)) byTeam.set(tn, []);
    for (const s of sessions) {
      if (!match(s)) continue;
      const tn = s.team || '—';
      if (!byTeam.has(tn)) byTeam.set(tn, []);
      byTeam.get(tn).push(s);
    }
    const out = [];
    for (const [tn, arr] of byTeam) {
      if (!arr.length && (q || tn === 'default')) continue;   // an empty team can be deleted here
      arr.sort((a, b) => {
        const al = a.exited ? 1 : 0, bl = b.exited ? 1 : 0;
        if (al !== bl) return al - bl;
        return (a.name || '').localeCompare(b.name || '');
      });
      out.push({ team: tn, agents: arr });
    }
    out.sort((a, b) => byProject(a.team, b.team));
    return out;
  });
  $effect(() => { if (node.widget === 'sessions') return followCrew(); });
  let liveCount = $derived(sessions.filter((s) => ['live', 'paused'].includes(statusLabel(s)) && !s.unknown).length);
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="leaf {focused ? 'is-focused' : ''}" class:alone={!canClose} data-leaf-id={node.id} onmousedown={onfocus} onfocusin={(e) => { if (!focused && e.target.matches('.xterm-helper-textarea')) onfocus(); }} oncontextmenu={(e) => { e.preventDefault(); onctxmenu(e.clientX, e.clientY); }} role="presentation">
  {#if canClose || node.widget === 'terminal' || node.widget === 'changes'}<!-- alone in its view it needs none, but for the agent that it shows -->
  <header class="leaf-head">
    <button class="wbtn" type="button" title={a.pane} aria-haspopup="menu" onclick={(e) => opens(e, 'widget')}><span>{cur.label}</span><Icon name="down" size={16} /></button>
    {#if node.widget === 'terminal' || node.widget === 'changes'}
      <button class="agent-pill" type="button" title={a.whichAgent(node.widget === 'changes')} aria-haspopup="menu" onclick={(e) => opens(e, 'agent')}>
        {#if boundName}<Face chat={faceOf(boundSession || { name: boundName })} size={24} />{/if}
        <b class="aname">{boundName ? calledOf(boundName, true) : a.chooseOne}</b>
        {#if boundSession}{@const st = statusLabel(boundSession)}<span class="status {st}" class:needs={needsYou(boundSession)} title={agentHalt(boundSession) || st}>{st === 'live' ? '' : statusText(boundSession)}</span>{/if}
        {#if costOf(boundSession)}<span class="cost" title={a.cost}>{costOf(boundSession)}</span>{/if}
        <Icon name="down" size={16} />
      </button>
    {/if}
    <span class="ctl"><Button sign="more" label={a.moreOfPane(cur.label)} aria-haspopup="menu" onclick={(e) => { e.stopPropagation(); const at = e.currentTarget.getBoundingClientRect(); onctxmenu(at.right - 192, at.bottom + 4); }} /></span>
  </header>
  {/if}

  <div class="leaf-body">
    {#if node.widget === 'sessions'}
      <div class="sessions">
        <div class="find">
          <input type="search" placeholder={a.filter} bind:value={sQuery} aria-label={a.filter} />
          <span class="sess-count">{a.live(liveCount)}</span>
        </div>
        <WsItself selected={isItself(selectedAgent)} onpick={onpickagent} onmenu={onagentctxmenu} />
        <div class="list">
          {#if sessionGroups.length === 0 || !sessions.length}<p class="none">{sessions.length ? a.noMatch : a.none}</p>{/if}
          {#each sessionGroups as g (g.team)}
            <section aria-label={projectName(g.team)}>
              <div class="team-row">
                <button class="team-label" type="button" oncontextmenu={(e) => { e.preventDefault(); e.stopPropagation(); onteamctxmenu(g.team, e.clientX, e.clientY); }} onclick={(e) => menuAt(e, onteamctxmenu, g.team)}>{projectName(g.team)}</button>
                <Button sign="more" label={w.frame.moreForTeam(g.team)} aria-haspopup="menu" onclick={(e) => menuAt(e, onteamctxmenu, g.team)} />
              </div>
              {#if !g.agents.length}<p class="none">{a.noneIn}</p>{/if}
              {#each g.agents as s (s.name)}
                {@const st = statusLabel(s)}
                <div class="srow" class:is-sel={selectedAgent === s.name} class:off={st === 'stopped'} oncontextmenu={(e) => { e.preventDefault(); e.stopPropagation(); onagentctxmenu(s.name, e.clientX, e.clientY); }}>
                  <button class="body" type="button" aria-current={selectedAgent === s.name ? 'true' : undefined} onclick={(e) => { e.stopPropagation(); onpickagent(s.name); }}
                    title={`${calledOf(s.name)}: ${isWhat(s)}${placeOf(s) ? ` on ${placeOf(s)}` : ''}, ${stepOf(s) || s.far?.says || agentHalt(s) || st}`}>
                    <span class="face"><Face chat={faceOf(s)} size={36} /><span class="srow-dot {st}" class:needs={needsYou(s)} title={agentHalt(s) || st}></span></span>
                    <span class="words">
                      <b class="srow-name">{calledOf(s.name)}</b>
                      {#if st === 'halted'}<span class="srow-halt" class:needs={needsYou(s)}>{agentHalt(s)}</span>{:else if s.far?.state === 'sign_in' && !s.exited}<span class="srow-halt needs">{a.signIn}</span>{:else}<span class="srow-role">{stepOf(s) || (st === 'stopped' ? a.isStopped : isWhat(s))}{#if placeOf(s)}<span class="srow-place"> · {placeOf(s)}</span>{/if}</span>{/if}
                    </span>
                  </button>
                  <span class="new-pane"><Button sign="plus" label={a.openNew(calledOf(s.name, true))} onclick={(e) => { e.stopPropagation(); onopenagentnew(s.name); }} /></span>
                  <Button sign="more" label={a.moreFor(calledOf(s.name, true))} aria-haspopup="menu" onclick={(e) => menuAt(e, onagentctxmenu, s.name)} />
                </div>
              {/each}
            </section>
          {/each}
        </div>
      </div>
    {:else if node.widget === 'terminal'}
      {#key node.id + '|' + (boundName || '')}
        {#if isItself(boundName)}<WsItselfWork {node} {refused} />{:else}<WsAgentWork name={boundName} session={boundSession} {sessions} {node} {refused} />{/if}
      {/key}
    {:else if node.widget === 'home'}
      <div class="full-host"><Home pane onwork={onpickagent} /></div>
    {:else if node.widget === 'project'}
      <div class="full-host"><State /></div>
    {:else if node.widget === 'kanban'}
      {#if hasRepo(kanbanAgent)}
        {@const repo = kanbanAgent.repo_url || kanbanAgent.github_url}
        {@const of = { project: kanbanAgent.team || 'default', agent: (kanbanAgent.team || 'default') === 'default' ? kanbanAgent.name : '' }}
        <div class="widget-host"><OneMoment><Board {repo} {...of} title={nameOf(repo, of.project)} onopen={(card) => openTicket({ ...of, number: card.number }, card.title)} /></OneMoment></div>
      {:else}<Empty title={a.noBoard} />{/if}
    {:else if node.widget === 'events'}
      <div class="sessions">
        <div class="find">
          <input type="search" placeholder={a.filterEvents} bind:value={evQuery} aria-label={a.filterEvents} />
          <span class="sess-count ev-count">{eventFeed.length}</span>
        </div>
        <div class="list events">
          {#each eventFeed as e, i (e.id ?? (e.at || '') + '|' + i)}
            <div class="ev-row"><span>{fmtTime(e.at)}</span><b>{e.kind || 'event'}</b><b>{(e.actor === 'operator' && e.by) || e.actor || ''}</b><span>{e.body || ''}</span></div>
          {/each}
          {#if eventFeed.length === 0}<p class="none">{events.length ? a.noEventLike : a.noEvents}</p>{/if}
        </div>
      </div>
    {:else if node.widget === 'chat'}
      <div class="full-host"><Chat {sessions} onwork={onpickagent} /></div>
    {:else if node.widget === 'transcript'}
      <!-- No team prop: TeamTranscript defaults to the first real team
           (the "all" aggregate was removed from the picker, 991e700). -->
      <div class="full-host"><TeamTranscript known={teams} {sessions} /></div>
    {:else if node.widget === 'changes'}
      <div class="full-host"><WsChanges agent={boundName} running={!!boundSession && !boundSession.exited && boundSession.live !== false} {sessions} onpick={onsetagent} /></div>
    {:else if node.widget === 'inspector'}
      {#if isItself(selectedAgent) && seenItself()}<WsItselfDetails />{:else}<CalmInspector boundSession={boundSession || focusedSession} {sessions} />{/if}
    {:else if node.widget === 'mcplog'}
      <div class="widget-host"><WidgetMCPLog {events} /></div>
    {/if}
  </div>
</div>

{#snippet face(s)}<Face chat={faceOf(s)} size={24} />{/snippet}
{#if menu?.of === 'widget'}
  <Menu label={a.pane} at={menu.at} onclose={() => (menu = null)} items={PANE_TYPES.map((p) => ({ label: p.label, checked: p.id === node.widget, onpick: () => onsetwidget(p.id) }))} />
{:else if menu}
  <Menu label={a.whichAgent(node.widget === 'changes')} at={menu.at} {face} onclose={() => (menu = null)}
    items={agentOptions.length ? agentOptions.map((s) => ({ label: s.name, more: statusText(s), face: s, checked: s.name === boundName, onpick: () => onsetagent(s.name) })) : [{ label: a.none, disabled: true }]} />
{/if}

<style>
  .leaf { container-type: inline-size; display: flex; flex-direction: column; width: 100%; height: 100%; min-width: 0; min-height: 0; background: var(--ground); overflow: hidden; }
  .is-focused:not(.alone) .leaf-head:has(.agent-pill) { box-shadow: inset 0 3px 0 0 var(--ink); } /* where one types */
  .leaf-head { flex: 0 0 auto; display: flex; align-items: center; gap: var(--s1); min-height: 48px; padding-inline-start: var(--s2); border-bottom: 1px solid var(--line); }
  .ctl { flex: 0 0 auto; margin-inline-start: auto; }
  .wbtn, .agent-pill { display: inline-flex; align-items: center; gap: var(--s2); min-width: 0; min-height: var(--size-tap); padding: 0 var(--s1); border: 0; background: none; font-size: var(--small); cursor: pointer; }
  .wbtn { flex: 0 0 auto; font-weight: var(--w-strong); }
  .wbtn:has(+ .agent-pill) { color: var(--soft); font-weight: var(--w-text); }
  .agent-pill { flex: 0 1 auto; }
  @media (hover: hover) { .wbtn:hover, .agent-pill:hover { text-decoration: underline; text-underline-offset: 3px; } }
  .leaf-head button > :global(svg) { flex: 0 0 auto; }
  .aname { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .status { flex: 0 3 auto; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--soft); } /* longer words, the name goes first */
  .status.live { flex: 0 0 auto; width: 9px; height: 9px; border-radius: 50%; background: var(--sea); }
  /* In a narrow pane the name needs the room: the state is its colour then, and stands in the title and in the list. */
  @container (max-width: 23rem) {
    .status:not(.live) { flex: 0 0 auto; width: 9px; height: 9px; border-radius: 50%; background: var(--soft); text-indent: 100%; }
    .status.needs { background: var(--red); }
  }
  .cost { flex: 0 1 auto; overflow: hidden; color: var(--soft); white-space: nowrap; }
  .needs { color: var(--red); font-weight: var(--w-strong); }

  .leaf-body { position: relative; flex: 1; min-width: 0; min-height: 0; overflow: hidden; }
  .leaf-body > :global(.empty) { margin: var(--s4); }
  .full-host { height: 100%; overflow: hidden; }
  .widget-host { display: flex; flex-direction: column; height: 100%; min-width: 0; min-height: 0; overflow: hidden; }
  .widget-host > :global(*) { flex: 1; min-height: 0; }

  .sessions { display: flex; flex-direction: column; height: 100%; min-height: 0; }
  .find { flex: 0 0 auto; display: flex; align-items: center; gap: var(--s3); padding: var(--s2) var(--s3); border-bottom: 1px solid var(--line); }
  .find input { flex: 1; min-width: 0; min-height: var(--size-tap); padding: 0 var(--s3); border: var(--size-stroke) solid var(--edge); border-radius: 0; background: var(--ground); color: var(--ink); font-size: max(1rem, 16px); }
  .find input::placeholder { color: var(--soft); opacity: 1; }
  .sess-count { color: var(--soft); font-size: var(--small); white-space: nowrap; }
  .list { flex: 1; min-height: 0; overflow-y: auto; padding-bottom: var(--s4); }
  .none { padding: var(--s2) var(--s3); color: var(--soft); font-size: var(--small); }
  section + section { margin-top: var(--s3); }
  .team-row { display: flex; align-items: center; padding-inline-start: var(--s3); }
  .team-label { flex: 1; min-width: 0; min-height: var(--size-tap); border: 0; background: none; color: var(--soft); font-size: var(--small); font-weight: var(--w-strong); text-align: start; overflow-wrap: anywhere; cursor: pointer; }
  .srow { display: flex; align-items: center; padding-inline-start: var(--s2); }
  @media (hover: hover) { .srow:hover { background: var(--tint); } }
  .srow.is-sel { background: var(--tint); box-shadow: inset 4px 0 0 var(--ink); }
  .body { flex: 1; min-width: 0; display: flex; align-items: center; gap: var(--s3); min-height: 52px; padding: var(--s1) 0; border: 0; background: none; text-align: start; cursor: pointer; }
  .off .face, .off .srow-name { opacity: 0.6; }
  .face { position: relative; flex: 0 0 auto; display: inline-flex; }
  .words { min-width: 0; flex: 1; display: grid; line-height: 1.25; }
  .srow-name, .srow-role { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .srow-role, .srow-halt { color: var(--soft); font-size: var(--small); }
  .srow-halt.needs { color: var(--red); }
  .srow-dot { position: absolute; inset-inline-end: -2px; bottom: -2px; width: 11px; height: 11px; border-radius: 50%; border: 2px solid var(--ground); background: var(--soft); }
  .srow-dot.live { background: var(--sea); }
  .srow-dot.needs { background: var(--red); }
  /* With a mouse the second way to an agent comes where one points; the first one is always there. */
  .new-pane { opacity: 0; }
  .srow:hover .new-pane, .new-pane:focus-within { opacity: 1; }

  .events { font-family: var(--code); font-size: var(--tiny); }
  .ev-row { display: grid; grid-template-columns: 4.5rem 7rem 6rem minmax(0, 1fr); gap: var(--s2); align-items: baseline; padding: var(--s1) var(--s3); border-bottom: 1px solid var(--line); }
  .ev-row > * { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .ev-row span { color: var(--soft); }

  /* A phone shows one pane at a time: nothing to split, close or lay out. */
  @media (pointer: coarse) { .new-pane { opacity: 1; } }
  @media (max-width: 719px) { .leaf-head:not(:has(.agent-pill)), .wbtn, .ctl, .new-pane { display: none; } }
</style>
