<!--
  One: one agent in the middle of the page Agents, the same while it works and after its end: who ordered it, what it runs on, what it did, made
  and called, and what its program itself wrote down (GET /api/v1/history/{id}, docs/adr/0069, 0078). While it runs, what one says in the field at the
  bottom goes to it. A run of something that comes by itself stands here too, with the ID "run-…".

    id       of the agent
    view     steps, what it did; results, what it made and what it used for it; record, what its program wrote down and what is known of it
    files    a snippet: the files that it changed, while it is there
    about    a snippet: what else is known of it, while it is there
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Notice from '../../parts/Notice.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { doesNow, placeOf } from '../../lib/agent.js';
  import { agentHalt } from '../../lib/agentHalt.js';
  import { calledOf, chatOf, looksAt, modelOf } from '../../lib/chats.svelte.js';
  import { askOnto, canContinue } from '../../lib/continue.svelte.js';
  import { crewOf } from '../../lib/crew.svelte.js';
  import { to } from '../../lib/here.svelte.js';
  import { atWork, isStopped } from '../../lib/lifecycle.js';
  import { live } from '../../lib/live.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { mayIn } from '../../lib/rights.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { size } from '../../lib/size.svelte.js';
  import { agentMenu, menuAt, ticketLink } from '../../frame/does.svelte.js';
  import { say, w } from '../../words/index.js';
  import Steps from './Steps.svelte';
  import { fileOf, give } from './file.js';
  import { agentOf, automations, followSteps, isAtWork, readAutomations, tabOf, tells, withNews } from './team.svelte.js';
  import { clockOf, forTime, shortly } from './times.js';

  let { id, view = 'steps', files, about } = $props();
  const t = w.team, o = t.one, f = w.frame, RAW = 60_000; // so many letters of the raw record are drawn

  let got = $state.raw(null), steps = $state.raw([]), trouble = $state(''), missing = $state(false);
  const session = $derived(agentOf(id)), run = $derived(id.startsWith('run-') ? automations.run(id.slice(4)) : null);
  const goes = $derived(session ? !session.exited && !isStopped(session) : isAtWork(run?.run)); // it runs
  const agent = $derived(session ? !session.exited : false);
  // A run that goes on is known from what started it. After its end it is written down as every other one.
  const ofRun = $derived(run && isAtWork(run.run) ? {
    agent: { id, name: run.of.name, team: '', kind: run.of.when.clock ? 'scheduled' : run.of.when.event ? 'event' : 'call', program_name: run.run.on, began: run.run.began ?? run.run.at, tokens: run.run.tokens ?? 0, by: run.of.mine ? '' : run.of.owner_name, of: run.of.id, tickets: [] },
    steps: [{ n: 0, at: run.run.began ?? run.run.at, kind: 'told', title: run.of.does }, ...(run.run.steps ?? []).map((s, i) => ({ n: i + 1, at: s.at, kind: 'called', of: 'tool', title: s.what }))], made: [], called: [],
  } : null);
  const all = $derived(ofRun ?? got), is = $derived(all?.agent), its = $derived(ofRun ? ofRun.steps : steps);

  let turn = 0, drawn = 0, late = 0;
  async function read() {
    clearTimeout(late); late = 0;
    const mine = ++turn, asked = id;
    try {
      const answer = await ask(`/history/${encodeURIComponent(asked)}`);
      if (asked !== id || mine < drawn) return; // asked again meanwhile: this one is still an answer
      drawn = mine; got = answer; steps = answer.steps; trouble = ''; missing = false;
    } catch (why) { if (asked === id && mine === turn) { if (why.status === 404) missing = true; else trouble = why.message; } }
  }
  const soon = () => { late ||= setTimeout(read, view === 'steps' ? 30_000 : 5000); }; // the steps come by themselves, all else is asked now and then
  let was = '';
  $effect(() => {
    const asked = id, follows = agent, runs = !!ofRun;
    untrack(() => { if (was !== asked) { was = asked; got = null; steps = []; trouble = ''; missing = false; raw = null; } });
    if (runs) return;
    untrack(read);
    if (!follows) return () => clearTimeout(late);
    const end = followSteps({ agent: asked }, { steps: (news) => { if (news.theirs) { steps = []; if (!is?.theirs) read(); return; } steps = withNews(steps, news.steps); soon(); }, gone: read, again: read });
    return () => { end(); clearTimeout(late); late = 0; };
  });
  // What one says in the field at the bottom goes to the one that is open, while it is.
  const speaks = $derived(agent && chatOf(session.name) ? session.name : ''); // its conversation can come after the page
  $effect(() => (speaks ? untrack(() => looksAt(speaks)) : undefined));

  const now = $derived(session ? doesNow(session, f) : ofRun ? { says: f.works, works: true } : null);
  const name = $derived(session ? calledOf(session.name) : is?.name ?? '');
  const tickets = $derived(is?.tickets?.length ? is.tickets : session && crewOf(session.name)?.ticket ? [crewOf(session.name).ticket] : []);
  const team = $derived(session?.team ?? is?.team ?? '');
  const orders = $derived(mayIn(team, 'work.order')); // who only looks is offered nothing that would be refused
  let clock = $state(Date.now());
  $effect(() => { if (!goes) return; const every = setInterval(() => (clock = Date.now()), 30_000); return () => clearInterval(every); });
  const facts = $derived(!is ? [] : [
    [o.by, is.by_agent ? calledOf(is.by_agent, true) : is.by || o.you],
    [o.program, [is.program_name || is.program || session?.program_name || session?.agent, session ? modelOf(session) : is.model].filter(Boolean).join(' · ')],
    [o.on, is.account_of === undefined ? '' : is.account_of ? o.ofAnother(is.account_of) : o.yours],
    [o.where, session ? placeOf(session) : is.where],
    is.ended ? [o.took, forTime((new Date(is.ended) - new Date(is.began)) / 1000)] : [o.worked, forTime((clock - new Date(is.began)) / 1000)],
    is.ended && [o.ended, clockOf(is.ended)],
    is.tokens && [o.tokens, shortly(is.tokens)],
  ].filter((one) => one?.[1]));

  // ---- what one does with it ----
  let said = $state(''), wrong = $state(''), busy = $state(false);
  $effect(() => { id; untrack(() => { said = ''; wrong = ''; }); });
  async function does(what, says) {
    if (busy) return;
    busy = true; said = ''; wrong = '';
    try { await what(); said = says; } catch (why) { wrong = why.message; }
    busy = false;
  }
  const interrupt = () => does(() => ask(`/sessions/${encodeURIComponent(session.name)}/interrupt`, 'POST'), o.interrupted);
  const stop = () => does(async () => { await tells(run.of.id, `runs/${run.run.id}/stop`); readAutomations(); }, '');

  // ---- what its program wrote down ----
  let raw = $state.raw(null); // { text, blob, cut, trouble }
  async function readRaw() {
    raw = null;
    const asked = id, { blob, cut, trouble } = await fileOf(`/history/${encodeURIComponent(asked)}/raw`);
    const text = blob ? await blob.slice(Math.max(0, blob.size - RAW)).text() : '';
    if (asked === id) raw = { blob, text: blob?.size > RAW ? text.slice(text.indexOf('\n') + 1) : text, cut: cut || blob?.size > RAW, trouble };
  }
  const written = $derived(!!is?.raw);
  $effect(() => { if (view === 'record' && written) untrack(() => { if (!raw) readRaw(); }); });
  // What it made is asked at once, and not with the next step only.
  $effect(() => { if (view === 'results') untrack(() => { clearTimeout(late); late = 0; if (got && goes && !ofRun) read(); }); });
  // The tools it used most, each with a bar beside the one that it used most of all.
  const used = $derived([...(all?.called ?? [])].sort((a, b) => b.count - a.count)), most = $derived(used[0]?.count || 1);
</script>

<div class="one" data-testid="one-agent" data-agent={id}>
  <header>
    <div class="who">
      <h2>{name || (missing ? o.gone : f.agentsHere)}</h2>
      {#if team || (is && is.kind !== 'agent')}<p class="soft">{[team ? projectName(team) : '', is && is.kind !== 'agent' ? t.kinds[is.kind] : ''].filter(Boolean).join(' · ')}</p>{/if}
    </div>
    {#if session}
      <div class="acts">
        {#if orders && canContinue(session)}<Button label={o.changeOf(name)} onclick={() => askOnto(session.name)}>{o.change}</Button>{/if}
        {#if orders && agent && !agentHalt(session)}<Button sign="halt" {busy} disabled={!atWork(session)} onclick={interrupt}>{o.interrupt}</Button>{/if}
        <Button sign="more" label={f.moreFor(name)} aria-haspopup="menu" onclick={(e) => menuAt(e, agentMenu, session.name)} />
      </div>
    {:else if ofRun && run.of.mine}<div class="acts"><Button sign="halt" {busy} onclick={stop}>{t.auto.stop}</Button></div>{/if}
  </header>
  {#if missing && !session}<p class="soft">{o.goneWhy}</p>
  {:else}
    <p class="state" class:needs={now?.needs}><i class:works={now?.works || (!now && is?.how === 'done')} aria-hidden="true"></i>{now?.says ?? (is ? [t.how[is.how] ?? t.how.ended, is.says && is.how !== 'done' ? is.says : ''].filter(Boolean).join(': ') : '')}</p>
    {#each tickets.slice(0, 3) as ticket (ticket.number)}<a class="ticket" {...ticketLink(ticket, team, session?.name ?? '')}>{w.home.ticket(ticket.number)} {ticket.title}</a>{/each}
    {#if tickets.length > 3}<p class="soft">{tickets.slice(3).map((x) => w.home.ticket(x.number)).join(', ')}</p>{/if}
    {#if said || wrong}<p class:needs={wrong} role={wrong ? 'alert' : 'status'}>{wrong || said}</p>{/if}
    {#if facts.length}
      <dl>{#each facts as [label, value] (label)}<div><dt>{label}</dt><dd>{value}</dd></div>{/each}
        {#if is.from}<div><dt>{o.from}</dt><dd><a href={to('agents', view, is.from)}>{o.before}</a></dd></div>{/if}
        {#if is.next}<div><dt>{o.next}</dt><dd><a href={to('agents', view, is.next)}>{o.after}</a></dd></div>{/if}
        {#if is.of && automations.one(is.of)}{@const a = automations.one(is.of)}<div><dt>{o.of}</dt><dd><a href={to('agents', 'steps', a.id)}>{a.name}</a></dd></div>{/if}
      </dl>
    {/if}
    {#if trouble && !all}<Trouble title={o.not} why={trouble} onagain={read} />
    {:else if !all}<Waiting what={o.the} rows={5} />
    {:else if is.theirs && view !== 'record'}<p class="soft">{is.theirs}</p>
    {:else}
      {#if trouble}<Notice trouble={trouble}>{o.not}</Notice>{/if}
      {#if view === 'steps'}
        {#if is.silent}<Empty title={t.noStep}>{o.silent}</Empty>
        {:else if its.length}<Steps steps={its} until={is.ended} left={all.left} />
        {:else}<Empty title={t.noStep}>{is.ended ? '' : t.noStepsWhy}</Empty>{/if}
      {:else if view === 'results'}
        {#if all.made.length}
          <h3>{o.made(say(all.made.length))}</h3>
          <Rows label={o.made(all.made.length)}>{#each all.made as m, i (i)}<Row title={o.thing(m)} more={[o.things[m.of] ?? '', o.changed(m), clockOf(m.at)].filter(Boolean).join(' · ')} {...m.ticket && team ? ticketLink({ number: m.ticket, title: m.title }, team) : {}} />{/each}</Rows>
        {:else}<Empty title={is.ended ? o.madeNoneEnd : o.madeNone} />{/if}
        {#if session && files}<h3>{w.agents.files}</h3>{@render files()}{/if}
        <h3>{w.agents.tools}</h3>
        {#if used.length}
          <ul class="used" role="list">{#each used as c, i (i)}<li><p><strong>{c.title}</strong><span>{[o.things[c.of] ?? '', c.failed ? o.failed(c.failed) : ''].filter(Boolean).join(' · ')}</span></p><i style:inline-size="{Math.max(2, Math.round((c.count / most) * 100))}%" aria-hidden="true"></i><b>{o.times(c.count)}</b></li>{/each}</ul>
        {:else}<p class="soft">{is.ended ? o.calledNoneEnd : o.calledNone}</p>{/if}
      {:else}
        {#if session && about}{@render about()}{/if}
        <h3>{w.agents.raw}</h3>
        {#if !is.raw}<p class="soft">{o.rawNone}</p>
        {:else}
          <p class="soft">{o.rawWhy}{raw?.cut ? ` ${o.rawEnd}` : ''}</p>
          {#if !raw}<Waiting what={o.rawThe} rows={4} />
          {:else if raw.trouble}<p class="soft" role="alert">{raw.trouble}</p>
          {:else}<Button onclick={() => give(raw.blob, `${name || 'agent'}.jsonl`)}>{o.load}</Button><pre role="region" aria-label={o.raw} tabindex="0">{raw.text}</pre>{/if}
        {/if}
      {/if}
    {/if}
  {/if}
</div>

<style>
  .one { display: grid; grid-template-columns: minmax(0, 1fr); justify-items: start; gap: var(--s3); min-width: 0; }
  .one > :global(*) { max-width: 100%; }
  .one > :global(:is(ul, .parts, .waiting, .trouble, .empty, .notice)) { justify-self: stretch; }
  p { margin: 0; }
  header { display: flex; flex-wrap: wrap; align-items: start; justify-content: space-between; gap: var(--s2) var(--s3); justify-self: stretch; }
  .who { min-width: 0; }
  h2, h3 { margin: 0; font-weight: var(--w-head); line-height: var(--l-head); overflow-wrap: anywhere; }
  h2 { font-size: var(--title); }
  h3 { margin-block-start: var(--s3); font-size: var(--name); }
  .soft { color: var(--soft); font-size: var(--small); }
  .used { display: grid; gap: var(--s2); margin: 0; padding: 0; list-style: none; }
  .used li { display: grid; grid-template-columns: minmax(0, 14rem) minmax(0, 1fr) auto; align-items: center; gap: var(--s3); min-height: 32px; }
  .used strong { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .used span, .used b { color: var(--soft); font-size: var(--small); font-weight: inherit; }
  .used i { block-size: 8px; border-radius: 4px; background: var(--sea); }
  .state { display: flex; align-items: center; gap: var(--s2); color: var(--soft); font-size: var(--small); font-weight: var(--w-strong); }
  .state i { flex: 0 0 auto; width: 10px; height: 10px; border-radius: 50%; border: 2px solid var(--edge); box-sizing: border-box; }
  .state .works { border-color: var(--sea); background: var(--sea); }
  .needs { color: var(--red); font-weight: var(--w-strong); }
  .ticket { display: inline-flex; align-items: center; min-height: var(--size-tap); margin-block: -6px; color: inherit; font-weight: var(--w-strong); text-underline-offset: 3px; overflow-wrap: anywhere; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); }
  dl { display: grid; grid-template-columns: repeat(auto-fill, minmax(128px, 1fr)); gap: var(--s3); justify-self: stretch; margin: 0; }
  dt { color: var(--soft); font-size: var(--tiny); }
  dd { margin: 0; font-size: var(--small); font-weight: var(--w-strong); overflow-wrap: anywhere; }
  dd a { display: inline-flex; align-items: center; min-height: var(--size-tap); margin-block: -12px; color: inherit; text-underline-offset: 3px; }
  pre { box-sizing: border-box; justify-self: stretch; max-height: 60vh; margin: 0; padding: var(--s3); border-radius: var(--round-s); background: var(--tint); font-size: var(--tiny); line-height: 1.5; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
