<!--
  TicketSheet: all that there is to say about one ticket: when it is proven, its way with the time of each step, who
  worked on it with which model and how many tokens, what somebody saw who did not build it, what it changes, and what
  was said about it. It lies over the page wherever the person is. What nobody knows is not there, or says so.

    project, number, agent   whose ticket, see lib/ticket.svelte.js
    title                    what whoever opened it knows already
    onclose
-->
<script>
  import AsOf from '../../parts/AsOf.svelte';
  import Button from '../../parts/Button.svelte';
  import Card from '../../parts/Card.svelte';
  import KindSign from '../../parts/KindSign.svelte';
  import Menu from '../../parts/Menu.svelte';
  import Pick from '../../parts/Pick.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import Words from '../chat/Words.svelte';
  import Tries from '../Tries.svelte';
  import Poker from './Poker.svelte';
  import Proof from './Proof.svelte';
  import StepRuns from '../project/StepRuns.svelte';
  import { askSheet, followSheet, intoEpic, nameOf, put, sheetAt, sheetOf, size, wayOf } from '../../lib/board.svelte.js';
  import { calledOf, page } from '../../lib/chats.svelte.js';
  import { followCrew, triesAt } from '../../lib/crew.svelte.js';
  import { to } from '../../lib/here.svelte.js';
  import { isPast } from '../../lib/moment.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { mayIn } from '../../lib/rights.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { canOpen, isHere } from '../../lib/work.svelte.js';
  import { draft } from '../../lib/written.svelte.js';
  import chat from '../../words/chat.js';
  import w from '../../words/board.js';
  import { long } from '../../words/state.js';

  let { project, number, agent = '', title = '', onclose = () => {} } = $props();

  const path = $derived(sheetAt({ project, number, agent }));
  $effect(() => followSheet(path));
  $effect(followCrew);
  const is = $derived(sheetOf(path)), sheet = $derived(is?.value), card = $derived(sheet?.card);
  const model = (id) => sheet.models?.[id] ?? id ?? '';
  const by = (b) => w.by({ ...b, agent: calledOf(b.agent) }, model(b.model), sheet.several);

  const way = $derived(sheet ? wayOf(sheet) : []);
  let ran = $state([]); // the steps with a key that an agent asked for in this ticket
  const stepsOf = $derived(sheet && !isPast() ? sheet.repo : '');
  async function readRuns(repo) {
    try { ran = (await ask(`/steps?repo=${encodeURIComponent(repo)}`)).runs.filter((r) => r.ticket === number); } catch { ran = []; } // the project says why
  }
  $effect(() => { if (stepsOf) readRuns(stepsOf); else ran = []; });
  const here = $derived(card?.column === 'proven' ? way.length - 1 : way.findIndex((s) => s.now));
  const next = $derived(here >= 0 ? way[here + 1]?.step : undefined);
  const of = $derived(sheet || project !== 'default' ? nameOf(sheet?.repo ?? '', project) : '');
  const mine = $derived(sheet?.asked?.to === 'person' && !card.waits_for);
  const last = $derived.by(() => {
    if (card?.column !== 'proven') return '';
    const mark = sheet.way.findLast((m) => m.step === 'proven');
    if (!mark) return '';
    return mark.how === 'closed' ? w.provenClosed(new Date(mark.at)) : w.provenBy(new Date(mark.at), by(mark.by) || w.somebody);
  });
  const hands = $derived((sheet?.hands ?? []).filter((h) => !h.person || h.built)); // a person who only looked stands beside what they saw
  const at = (iso) => w.when(new Date(iso));

  // How often the team room names it. It is no part of the ticket, so it is missing when nobody says it.
  let named = $state(0);
  $effect(() => {
    named = 0;
    let left = false;
    if (project !== 'default') ask(`/teams/${encodeURIComponent(project)}/ticket-mentions`).then((all) => { if (!left) named = all[`#${number}`] ?? 0; }, () => {});
    return () => { left = true; };
  });

  // ─── what the person does ────────────────────────────────────────
  let says = $state(false), sends = $state(''), done = $state(''), refused = $state(''), noSize = $state(''), menu = $state(null), field = $state();
  const orders = $derived(mayIn(project, 'work.order'));
  const targets = $derived(card ? ['ready', 'work', 'built', 'proven', 'parked'].filter((id) => id !== card.column && !(id === 'ready' && card.column === 'wishes')) : []);
  async function puts(to, words = '') {
    sends = to; refused = ''; done = '';
    try {
      const answer = await put(sheet.repo, number, to, words);
      await askSheet(path);
      says = false; said.value = '';
      done = w.moved('', number, to, answer.column, answer.told);
    } catch (e) { refused = e.message; }
    sends = '';
  }
  async function sizes(points) { // false when it was refused
    refused = ''; done = ''; noSize = '';
    try {
      await size(sheet.repo, number, points);
      await askSheet(path);
      done = w.sized('', number, points);
    } catch (e) { noSize = e.message; return false; }
  }
  const epics = $derived(sheet?.epic && !sheet.epics.some((e) => e.number === sheet.epic.number) ? [sheet.epic, ...sheet.epics] : sheet?.epics ?? []); // also the closed one that it is in
  let goes = $state(-1); // into this epic
  async function belongs(epic) {
    goes = epic; refused = ''; done = '';
    try {
      await intoEpic(sheet.repo, number, epic);
      await askSheet(path);
      done = w.inEpic('', number, epics.find((e) => e.number === epic)?.name);
    } catch (e) { refused = e.message; }
    goes = -1;
  }
  async function toRoom() {
    const of = { repo: sheet.repo, num: number }; // what is known of it goes with the sheet
    await onclose();
    page.showsRoom(project, of);
  }
  const said = draft(() => `ticket ${project} ${agent} ${number}`), writes = $derived(says || !!said.value); // what they began stands open, also after a reload
  $effect(() => { if (says) field?.focus(); });
  function moves(e) {
    const box = e.currentTarget.getBoundingClientRect();
    menu = { x: box.left, y: box.top };
  }
</script>

{#snippet actions()}
  <p class="done" role="status">{done}</p>
  {#if writes}
    <form class="says" onsubmit={(e) => { e.preventDefault(); if (said.value.trim()) puts('work', said.value); }}>
      <label for="ticket-says">{w.whatNot}</label>
      <textarea id="ticket-says" bind:this={field} bind:value={said.value} rows="3" aria-describedby="ticket-says-why"></textarea>
      <p id="ticket-says-why">{w.whatNotWhy}</p>
      <div>
        <Button full type="submit" busy={sends === 'work'} disabled={!said.value.trim()}>{w.sendNot}</Button>
        <Button onclick={() => { says = false; said.value = ''; }}>{said.value.trim() ? chat.drop : w.cancel}</Button>
      </div>
    </form>
  {:else}
    {#if card.column === 'built' || mine}
      <Button full busy={sends === 'proven'} onclick={() => puts('proven')}>{w.works}</Button>
      <Button onclick={() => (says = true)}>{w.worksNot}</Button>
    {:else if card.column === 'proven'}<Button onclick={() => (says = true)}>{w.worksNot}</Button>{/if}
    <Button onclick={moves} aria-haspopup="menu" busy={!!sends && sends !== 'proven'}>{w.move}</Button>
  {/if}
{/snippet}

<Sheet title={card?.title || title || w.ticket(number)} kicker={card ? w.kicker(number, of, card.type, card.points, card.guessed, card.own) : w.ticket(number, of)} fixed={writes} {onclose} actions={card && orders ? actions : undefined} data-testid="ticket">
  {#if !sheet && is?.failed}
    <Trouble title={w.sheetFailed} why={is.failed} onagain={() => askSheet(path)} />
  {:else if !sheet}
    <Waiting what={w.theTicket} rows={5} />
  {:else}
    {#if noSize}<div class="gap"><Trouble title={w.notSized(card.title)} why={noSize} /></div>{/if}
    {#if refused}<div class="gap"><Trouble title={w.notMoved(card.title)} why={refused} /></div>{/if}
    {#if isPast()}<p class="soft gap">{w.asItIsNow}</p>{/if}
    {#if is.failed}<p class="soft gap" role="status">{w.sheetOld(is.at)}</p>{:else}<AsOf of={path} at={is.at} />{/if}
    {#if sheet.error}<p class="soft gap" role="status">{w.wordsMissing(sheet.error)}</p>{/if}

    <div class="is" data-testid="ticket-epic">
      <KindSign kind={card.kind} type={w.type(card.type)} named />
      {#if !orders}{#if sheet.epic}<span>{w.epicOf}: {sheet.epic.name}</span>{/if}
      {:else if epics.length}<Pick label={w.epicOf} value={String(goes >= 0 ? goes : sheet.epic?.number ?? 0)} disabled={goes >= 0} onchange={(n) => belongs(Number(n))}><option value="0">{w.noEpic}</option>{#each epics as e (e.number)}<option value={String(e.number)}>{e.name}</option>{/each}</Pick>{/if}
    </div>
    {#if sheet.proven_when}<p><b>{w.provenWhen}</b> {sheet.proven_when}</p>
    {:else if !sheet.error}<p><b>{w.notNamed}</b></p>{/if}
    <p class="soft">{w.rule(card.type, sheet.rule)}</p>

    {#if card.held?.reds}<p class="gap-top" data-testid="ticket-held"><b>{w.held(card.held.reds, card.held.by && calledOf(card.held.by))}</b></p>{/if}
    {#if card.held?.test || card.held?.no_test}<p class="gap-top" data-testid="ticket-test">{card.held.test ? w.testFirst(calledOf(card.held.test)) : w.noTest}</p>{/if}
    {#if card.elsewhere?.length}<p class="gap-top" data-testid="ticket-waits"><b>{w.waitsElsewhere([...new Set(card.elsewhere.map((e) => projectName(e.project)))], long(Math.max(0, Date.now() - Date.parse(card.elsewhere[0].since))))}</b> <Button quiet href={to('waits')}>{w.whoWaits}</Button></p>{/if}
    {#if sheet.waited >= 60}<p class="soft">{w.waitedElsewhere(long(sheet.waited * 1000))}</p>{/if}
    {#if mine}
      <div class="ask"><Card ask title={w.asked} data-testid="ticket-ask">{w.askedBy(calledOf(sheet.asked.by.agent))}{#if sheet.asked.words}<Words text={sheet.asked.words} by={sheet.asked.by.agent} />{/if}</Card></div>
    {:else if sheet.asked}<p class="gap-top">{w.asksOther(calledOf(card.waits_for || sheet.asked.to), calledOf(sheet.asked.by.agent))}</p>{#if sheet.asked.words}<Words text={sheet.asked.words} by={sheet.asked.by.agent} />{/if}{/if}

    {#if sheet.counts && (card.column === 'built' || mine)}<p class="gap-top" data-testid="ticket-counts">{sheet.counts}</p>{/if}

    <h3>{w.way}</h3>
    <div class="way" style:--many={way.length} aria-hidden="true">
      {#each way as s (s.step)}<i class:seen={s.seen} class:now={s.now} title={w.step(s.step)}></i>{/each}
      <!-- The name begins under its part, or before it where there is too little room. -->
      {#if here >= 0}<p style:--here={here}><b>{way[here].now ? w.isAt(way[here].step) : w.step('proven')}</b>{#if next}<span class="soft">{w.then(next)}</span>{/if}</p>{/if}
    </div>
    <p class="heard">{w.wayHeard(way.filter((s) => s.seen).map((s) => w.step(s.step)), way[here]?.now && w.isAt(way[here].step), next && w.step(next))}</p>
    <p>{w.stands(card, last, calledOf(card.agent), sheet.steps.includes('read'))}</p>
    <details>
      <summary>{w.steps}</summary>
      <ol>{#each sheet.way as m, i (i)}<li><time datetime={m.at}>{at(m.at)}</time><span>{w.mark(m)}{#if by(m.by)}<span class="soft">, {by(m.by)}</span>{/if}</span></li>{/each}</ol>
    </details>

    {#if sheet.proofs.length}
      <h3>{w.proofs}</h3>
      {#each sheet.proofs as p (p.id)}<Proof proof={p} sheet={path} who={by(p.by)} />{/each}
    {/if}

    <h3>{w.about_}</h3>
    {#if !sheet.text}<p class="soft">{sheet.error ? '…' : w.noText}</p>
    {:else if sheet.text.length < 900}<Words text={sheet.text} repo={isHere(sheet.repo) ? '' : sheet.repo} by={agent || card.agent} />
    {:else}<details class="long"><summary>{sheet.text.slice(0, 160).replace(/\s\S*$/, '')} …</summary><Words text={sheet.text} repo={isHere(sheet.repo) ? '' : sheet.repo} by={agent || card.agent} /></details>{/if}

    {#if card.column !== 'proven' || sheet.poker || sheet.yours}<Poker {sheet} onsize={sizes} may={orders} />{/if}

    <h3>{w.work}</h3>
    {#if hands.length}
      <Rows>{#each hands as h, i (i)}<Row title={h.person ? w.you(sheet.several) : calledOf(h.agent)} more={w.hand(h, model(h.model), card.column === 'work' && !card.handed && card.agent === h.agent && i === hands.findLastIndex((o) => o.agent === h.agent))}>{#if h.uses?.length > 1}<p class="soft">{w.uses(h.uses)}</p>{/if}</Row>{/each}</Rows>
    {:else}<p class="soft">{['ready', 'wishes', 'parked'].includes(card.column) ? w.noHands : w.noHandsThen}</p>{/if}
    {#if !isPast()}<Tries tries={triesAt(project, number)} whose />{/if}

    {#if sheet.pulls.length || sheet.no_pulls}
      <h3>{w.pulls}</h3>
      <Rows>{#each sheet.pulls as p (p.number)}
        <Row title={p.title || `#${p.number}`} more={w.pull(p)} href={canOpen(p.url) ? p.url : undefined} target={canOpen(p.url) ? '_blank' : undefined} rel={canOpen(p.url) ? 'noopener noreferrer' : undefined}>
          {#snippet tail()}{#if p.added !== undefined}<span class="lines"><span aria-hidden="true">+{w.say(p.added)} −{w.say(p.removed)}</span><span class="heard">{w.lines(p.added, p.removed)}</span></span>{/if}{/snippet}
        </Row>
      {/each}</Rows>
      {#if sheet.no_pulls}<p class="soft">{w.noPulls(sheet.no_pulls)}</p>{/if}
    {/if}

    {#if ran.length}
      <h3>{w.withKey}</h3>
      <StepRuns runs={ran} onchange={() => readRuns(stepsOf)} />
    {/if}

    {#if sheet.talk.length || sheet.older}
      <h3>{w.talk}</h3>
      {#if sheet.older}<p class="soft">{w.olderWords(sheet.older, sheet.server)}</p>{/if}
      <ul class="talk" role="list">{#each sheet.talk as r (r.id)}<li><p class="soft"><b>{r.agent ? calledOf(r.agent) : r.author}</b>, <time datetime={r.at}>{at(r.at)}</time></p><Words text={r.text} repo={isHere(sheet.repo) ? '' : sheet.repo} by={r.agent || agent || card.agent} /></li>{/each}</ul>
    {/if}

    {#if named || card.labels?.length || canOpen(card.url)}
      <div class="foot">
        {#if card.labels?.length}<p class="soft">{w.labels}: {card.labels.map((l) => l.name).join(', ')}</p>{/if}
        {#if named}<Button sign="room" onclick={toRoom}>{w.inRoom(named)}</Button>{/if}
        {#if canOpen(card.url)}<Button href={card.url} target="_blank" rel="noopener noreferrer">{w.atServer(sheet.server)}</Button>{/if}
      </div>
    {/if}
  {/if}
</Sheet>
{#if menu}<Menu label={w.moves(card.title)} at={menu} onclose={() => (menu = null)} items={targets.map((id) => ({ label: w.moveTo(id), onpick: () => puts(id) }))} />{/if}

<style>
  h3 { margin: var(--s4) 0 var(--s1); }
  .soft { color: var(--soft); font-size: var(--small); }
  .gap { margin-bottom: var(--s3); }
  .is { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s1) var(--s3); margin-bottom: var(--s3); }
  .gap-top, .ask { margin-top: var(--s3); }
  .way { display: grid; grid-template-columns: repeat(var(--many), 1fr); gap: 4px 3px; margin: var(--s2) 0 var(--s1); }
  .way p { grid-area: 2 / 1 / auto / -1; display: flex; align-items: baseline; white-space: nowrap; }
  .way p::before { content: ''; flex: 0 1 calc(100% * var(--here) / var(--many)); }
  .way .soft { margin-inline-start: var(--s2); }
  /* What nobody saw stays empty, with a border that can be seen; where it is now is on the sun, with one too. */
  .way i { grid-row: 1; height: 14px; box-shadow: inset 0 0 0 1px var(--edge); }
  .way .seen { background: var(--ink); box-shadow: none; }
  .way .now { background: var(--sun); box-shadow: inset 0 0 0 var(--size-stroke) var(--ink); }
  details { margin-top: var(--s1); }
  summary { display: flex; align-items: center; min-height: var(--size-tap); cursor: pointer; font-weight: var(--w-strong); text-decoration: underline; text-underline-offset: 3px; }
  .long summary { font-weight: inherit; }
  .long[open] summary { color: var(--soft); }
  ol { margin: 0; padding: 0; list-style: none; }
  ol li { display: grid; grid-template-columns: 8.5rem 1fr; gap: var(--s2); padding: var(--s1) 0; font-size: var(--small); }
  time { font-variant-numeric: tabular-nums; }
  ol time { color: var(--soft); }
  .lines { font-size: var(--small); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .talk { margin: 0; padding: 0; list-style: none; }
  .talk li { padding: var(--s2) 0; border-top: 1px solid var(--line); }
  .talk li:first-child { border-top: 0; }
  .foot { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); margin-top: var(--s4); padding-top: var(--s3); border-top: 1px solid var(--line); }
  .foot p { flex-basis: 100%; }
  .done { flex: 0 0 100%; font-weight: var(--w-strong); }
  .done:empty { display: none; }
  .says { flex: 1; min-width: 0; display: grid; gap: var(--s1); }
  .says label { font-weight: var(--w-strong); }
  .says textarea { width: 100%; padding: 10px 12px; border: var(--size-stroke) solid var(--ink); border-radius: 0; background: var(--ground); color: var(--ink); font: inherit; resize: vertical; }
  .says p { color: var(--soft); font-size: var(--small); }
  .says div { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s1); }
</style>
