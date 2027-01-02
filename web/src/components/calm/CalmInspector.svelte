<!--
  CalmInspector: one agent. What it is for, how it is now, on what it runs, and what one can do with it.

    boundSession   the agent, as the workspace told it last
    sessions       all of them: one of the others can take over its work
    named          false where components/team/One.svelte stands above it: that one has its name, its project, how it is, its ticket, its program and
                   model and the place where it runs elsewhere, and nothing of it is said a second time
-->
<script>
  import Bar from '../../parts/Bar.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Field from '../../parts/Field.svelte';
  import Face from '../chat/Face.svelte';
  import { calledOf, chatOf, modelOf } from '../../lib/chats.svelte.js';
  import { comingBack } from '../../lib/comingBack.js';
  import { agentHalt, haltAdvice } from '../../lib/agentHalt.js';
  import { needsYou } from '../../lib/chats.svelte.js';
  import { lifecycle, question, callAgent, isStopped, keyboardTo } from '../../lib/lifecycle.js';
  import { askOnto, canContinue, stepOf } from '../../lib/continue.svelte.js';
  import AskFirst from '../ws/AskFirst.svelte';
  import { ticketLink } from '../../frame/does.svelte.js';
  import { doesNow, forWhat } from '../../lib/agent.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { crewOf, followCrew } from '../../lib/crew.svelte.js';
  import { hostOf, pathOf } from '../../lib/git.js';
  import { canOpen } from '../../lib/work.svelte.js';
  import { w } from '../../words/index.js';

  let { boundSession = null, sessions = [], named = true } = $props();
  const a = w.agent;

  let busy = $state('');
  let actionError = $state('');
  let handoffOpen = $state(false);
  let handoffTarget = $state('');

  let s = $derived(boundSession);

  // Its repository has a name, and a link only where a person can open it: that of the built-in Git server has an address which only
  // Agenity and its agents reach. The daemon reads it from the clone; from the name of the folder nobody could tell it for certain.
  const repo = $derived((s?.repo_url || '').replace(/^git@([^:]+):/, 'https://$1/').replace(/\/$|\.git\/?$/, ''));
  const opens = $derived(canOpen(repo));
  const ticket = $derived(s && crewOf(s.name)?.ticket);
  $effect(followCrew);

  // What the agent that looks after the others has said about it last, from 0 to 10 (runtime.Scorecard).
  const axes = $derived(s?.scorecard ? Object.keys(a.axes).filter((k) => s.scorecard[k] > 0) : []);

  // How it is, in one word. Red only where this person has to do something.
  const is = $derived(!s ? '' : s.exited ? 'exited' : isStopped(s) ? 'stopped' : agentHalt(s) ? 'halted' : s.live === false ? 'offline' : s.unknown ? 'unknown' : 'live');
  const note = $derived(!s ? '' : s.continues ? `${stepOf(s)}.` : s.coming_back ? comingBack(s) : agentHalt(s) ? haltAdvice(s, calledOf) : s.far?.says && !s.exited ? s.far.says : s.note || '');

  const noted = $derived(note && (named || note !== `${doesNow(s, w.frame).says}.`)); // it is not said above already

  let asking = $state(null);   // { title, text, yes, danger?, onyes }: a question that stands open

  async function act(name, kind, anyway = false) {
    busy = kind; actionError = '';
    if (kind !== 'stop' && kind !== 'delete') keyboardTo(name);
    actionError = await callAgent(name, kind, { anyway, called: calledOf(name, true), ask: (q) => { asking = { ...q, onyes: () => { asking = null; act(name, kind, q.anyway); } }; } });
    busy = '';
  }
  function pick(kind) {
    const name = s.name, q = question(kind, s, calledOf(name, true));
    if (q) asking = { ...q, onyes: () => { asking = null; act(name, kind); } };
    else act(name, kind);
  }

  async function doHandoff(anyway = false) {
    if (!s || !handoffTarget) return;
    busy = 'handoff'; actionError = '';
    try {
      const e = await ask(`/sessions/${encodeURIComponent(s.name)}/handoff${anyway ? `?anyway=${anyway}` : ''}`, 'POST', { target: handoffTarget });
      handoffOpen = false; handoffTarget = ''; actionError = e.note || ''; // the source may still run
    } catch (e) {
      if (e.anyway) asking = { ...w.works.asks.anyway.start(calledOf(handoffTarget, true)), text: e.message, onyes: () => { asking = null; doHandoff(e.anyway); } };
      else actionError = e.message;
    }
    busy = '';
  }

  let handoffOptions = $derived(sessions.filter((x) => x.name !== s?.name && !x.exited && x.live !== false));
</script>

<div class="inspector" class:named>
  {#if !s}<Empty title={a.choose} />
  {:else}
    {#if named}<div class="who">
      <Face chat={chatOf(s.name) || s} size={44} />
      <div>
        <h3>{calledOf(s.name, true)}</h3>
        <p class="soft">{[forWhat(s), projectName(s.team)].filter(Boolean).join(' · ') || w.frame.helper}</p>
      </div>
      <span class="state {is}" class:needs={needsYou(s)}>{is === 'halted' ? agentHalt(s).split(',')[0] : a.is[is]}</span>
    </div>{/if}
    {#if noted}<p class="note" class:needs={needsYou(s)} role="status">{note}</p>{/if}

    <dl>
      {#if !named && forWhat(s)}<div class="fact"><dt>{a.worksAs}</dt><dd>{forWhat(s)}</dd></div>{/if}
      {#if named && ticket}<div class="fact"><dt>{w.frame.itsTicket}</dt><dd><a {...ticketLink(ticket, s.team, s.name)}>{w.home.ticket(ticket.number)} {ticket.title}</a></dd></div>{/if}
      {#if calledOf(s.name) !== s.name}<div class="fact"><dt>{w.frame.handle}</dt><dd>@{s.name}</dd></div>{/if}
      {#if named && modelOf(s)}<div class="fact"><dt>{a.model}</dt><dd>{modelOf(s)}</dd></div>{/if}
      {#if named && (s.program_name || s.agent)}<div class="fact"><dt>{a.program}</dt><dd>{s.program_name || s.agent}</dd></div>{/if}
      {#if named || !s.where}<div class="fact"><dt>{a.runsOn}</dt><dd>{s.where ? s.far?.place ?? s.where : s.container_runtime === 'bare' ? a.beside : a.thisOne}</dd></div>{/if}
      {#if named || is !== 'live'}<div class="fact"><dt>{a.active}</dt><dd>{s.idle_seconds == null || s.idle_seconds < 0 ? a.notYet : s.idle_seconds < 6 ? a.now : a.ago(s.idle_seconds)}</dd></div>{/if}
      {#if !repo && !s.where && s.cwd}<div class="fact"><dt>{a.folder}</dt><dd>{s.cwd}</dd></div>{/if}
      {#if s.branch}<div class="fact"><dt>{a.branch}</dt><dd>{s.branch}</dd></div>{/if}
      {#if repo}<div class="fact"><dt>{a.repository}</dt><dd>{#if opens}<a href={repo} target="_blank" rel="noreferrer noopener" title={repo}>{hostOf(repo)}/<wbr />{pathOf(repo)}</a>{:else}{pathOf(repo)}{/if}</dd></div>{/if}
    </dl>

    {#if axes.length || s.last_verdict}
      <section aria-label={a.judged}>
        <h4>{a.judged}</h4>
        {#each axes as k (k)}<Bar label={a.axes[k]} part={s.scorecard[k] / 10} says={a.ofTen(s.scorecard[k])} />{/each}
        {#if s.scorecard?.note}<p class="soft">{s.scorecard.note}</p>{/if}
        {#if s.last_verdict}<p><b>{a.verdict[s.last_verdict] ?? s.last_verdict}</b>{#if s.last_verdict_msg}<br />{s.last_verdict_msg}{/if}</p>{/if}
      </section>
    {/if}

    <div class="actions">
      {#if named}<Button disabled={!!busy || !canContinue(s)} onclick={() => askOnto(s.name)}>{a.goOnWith}</Button>{/if}
      {#each lifecycle(s) as it (it.kind)}<Button danger={it.danger} busy={busy === it.kind} disabled={!!busy && busy !== it.kind || it.disabled} onclick={() => pick(it.kind)}>{it.label}</Button>{/each}
      {#if !s.coming_back}<Button disabled={!!busy || !handoffOptions.length} aria-expanded={handoffOpen} onclick={() => (handoffOpen = !handoffOpen)}>{a.handOver}</Button>{/if}
    </div>
    {#if handoffOpen}
      <form onsubmit={(e) => { e.preventDefault(); doHandoff(); }}>
        <Field label={a.handTo}>
          <select bind:value={handoffTarget}>
            <option value="">{a.chooseOne}</option>
            {#each handoffOptions as o (o.name)}<option value={o.name}>{calledOf(o.name, true)}</option>{/each}
          </select>
        </Field>
        <Button full type="submit" busy={busy === 'handoff'} disabled={!handoffTarget}>{a.handYes(calledOf(handoffTarget, true))}</Button>
      </form>
    {/if}
    {#if actionError}<p class="note needs" role="alert">{actionError}</p>{/if}
    {#if asking}<AskFirst {...asking} onno={() => (asking = null)} />{/if}
  {/if}
</div>

<style>
  .inspector { height: 100%; overflow: auto; padding: var(--s4); display: flex; flex-direction: column; gap: var(--s4); }
  .inspector:not(.named) { max-width: 40rem; padding: 0 0 var(--s4); }
  .who { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); }
  .who > div { flex: 1 1 8rem; min-width: 0; overflow-wrap: anywhere; }
  .soft { color: var(--soft); font-size: var(--small); }
  .state { flex: 0 0 auto; padding: 2px var(--s2); border: 1px solid var(--edge); font-size: var(--small); font-weight: var(--w-strong); }
  .live { border-color: var(--sea); color: var(--sea); }
  .state.needs { border-color: var(--red); color: var(--red); }
  .note { padding: var(--s2) var(--s3); border-inline-start: 4px solid var(--edge); background: var(--tint); overflow-wrap: anywhere; }
  .note.needs { border-color: var(--red); }
  dl { margin: 0; }
  .fact { display: flex; justify-content: space-between; align-items: baseline; gap: var(--s4); padding: var(--s2) 0; border-top: 1px solid var(--line); }
  .fact:first-child { border-top: 0; }
  dt { flex: 0 0 auto; color: var(--soft); }
  dd { min-width: 0; text-align: end; overflow-wrap: anywhere; }
  dd a { display: inline-block; padding-block: 11px; margin-block: -11px; color: inherit; text-underline-offset: 3px; }
  h4 { margin-bottom: var(--s1); font-size: var(--small); color: var(--soft); }
  section p { margin-top: var(--s2); overflow-wrap: anywhere; }
  .actions { display: flex; flex-wrap: wrap; gap: var(--s2); }
  form { display: flex; flex-wrap: wrap; align-items: flex-end; gap: var(--s3); }
  form > :global(.field) { flex: 1 1 12rem; }
</style>
