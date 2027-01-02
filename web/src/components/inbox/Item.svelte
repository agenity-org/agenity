<!--
  Item: one thing of the Inbox, beside the list or over it (docs/adr/0065): what is asked, what it means, the form for the answer (Answers), what waits for
  it, what was said about it, and how it got here. The person can always ask back: whoever wrote it hears it, and it stays open. What an agent wrote runs
  nothing here (Words).

    id        of GET /api/v1/inbox/<id>
    row       what the list knows of it already
    onclose
    onnews    something has changed: the list is read again
-->
<script>
  import { tick, untrack } from 'svelte';
  import { ticketLink } from '../../frame/does.svelte.js';
  import { calledOf, page } from '../../lib/chats.svelte.js';
  import { to } from '../../lib/here.svelte.js';
  import { inOneLine, thenWas, whenWas } from '../../lib/home.svelte.js';
  import { asksBack, does, itemAt, tomorrowMorning, watchInbox, whenIs } from '../../lib/inbox.svelte.js';
  import { hasPlan, readPlan } from '../../lib/plan.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { canOpen, workAt } from '../../lib/work.svelte.js';
  import { answering, draft, sayingUnder, sendsAgain, throwAway } from '../../lib/written.svelte.js';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Fold from '../../parts/Fold.svelte';
  import ProjectMark from '../../parts/ProjectMark.svelte';
  import SayBox from '../../parts/SayBox.svelte';
  import Side from '../../parts/Side.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { w } from '../../words/index.js';
  import Words from '../chat/Words.svelte';
  import Look from '../home/Look.svelte';
  import Shown from '../home/Shown.svelte';
  import Answers from './Answers.svelte';
  import StepProgram from './StepProgram.svelte';
  import StepYes from './StepYes.svelte';

  let { id, row = undefined, onclose = () => {}, onnews = () => {} } = $props();
  const t = w.inbox;

  let is = $state.raw(null), no = $state.raw(null), since = $state(0), watch = null;
  $effect(() => {
    const path = itemAt(id);
    untrack(() => { watch = watchInbox(path, (got, trouble, at) => { if (got) { is = got; since = at; } no = trouble; }); });
    return () => watch.end();
  });
  // Whoever has it open has seen it.
  let seen = false;
  $effect(() => {
    if (!is?.unread || seen || document.visibilityState !== 'visible') return;
    seen = true;
    does(id, 'read').then(onnews, () => { seen = false; });
  });

  const kept = $derived(answering(id));
  const sent = $derived(is && !is.ended && kept && !kept.why && !(kept.arrived && kept.arrivedAt < since) ? kept : null);
  const own = draft(() => `inbox ${id}`);
  let wrong = $state(''), busy = $state(''), way = $state(false), large = $state(false);
  $effect(() => {
    if (kept?.arrived) untrack(() => { watch?.again(); onnews(); });
    else if (kept?.why && kept.question) untrack(() => { // it was not taken, and they can say it again
      wrong = kept.why;
      if (kept.typed) { own.value ||= kept.typed; tick().then(() => whole?.querySelector('textarea')?.focus()); }
      throwAway(kept.id);
      watch?.again();
    });
  });

  // The button that they pressed is gone with the form: the keyboard goes on at what stands there now.
  let whole = $state();
  $effect(() => { if (sent || is?.ended) untrack(() => tick().then(() => { if (!document.activeElement || document.activeElement === document.body) whole?.querySelector('.panel')?.focus({ preventScroll: true }); })); });

  const kind = $derived(is?.kind ?? row?.kind), form = $derived(is?.form), acts = $derived(!!is?.acts && !is.ended);
  const offers = $derived(kind === 'news' && form === 'yes' && !is.ended); // one can do something about it, and nothing waits for that (docs/adr/0098)
  const from = $derived(is?.to || is?.from || row?.from || ''), who = $derived(calledOf(from));
  const mine = $derived(!!is?.to); // they have asked it themselves
  const title = $derived(is?.title ?? row?.title ?? w.parts.messages[kind] ?? t.title);
  const kicker = $derived(kind ? [mine && !is.answer ? t.asked : t.came(w.parts.messages[kind], from === 'you' ? '' : who), is && whenWas(is.at)].filter(Boolean).join(', ') : '');
  const more = $derived(is && inOneLine(is.text, 1e6) !== is.title ? is.text : ''); // the name is not said twice
  const opens = $derived((is?.opens || []).map((o) => ({ to: o, work: workAt(o, from) })).filter((o) => o.work || canOpen(o.to)));
  const ticket = $derived(is?.ticket ? ticketLink({ number: is.ticket, title: is.ticket_title }, is.project, is.from) : null);
  const said = $derived([...(is?.thread ?? []), ...sayingUnder(id).filter((m) => !(m.arrivedAt < since)).map((m) => ({ id: m.id, me: true, text: m.body, at: m.at, waits: true, noLine: m.noLine, why: m.why })).filter((m) => !is?.thread?.some((l) => l.id === m.id))]);
  const words = $derived(acts && ['question', 'task'].includes(kind) && form !== 'text' && form !== 'proof' && form !== 'yes'); // words are an answer too
  const talks = $derived(!!is && !sent && (words || is.back) && !(acts && (form === 'text' || form === 'proof')) && !(mine && !is.answer));

  async function later(until) {
    busy = 'later'; wrong = '';
    try { is = (await does(id, 'later', { until })) ?? is; watch.again(); onnews(); } catch (e) { wrong = e.message; }
    busy = '';
  }
  function say(text) {
    wrong = '';
    if (words && !text.trim().endsWith('?')) form_.gives({ text: text.trim() }, text.trim(), text);
    else asksBack(id, text.trim());
  }
  let form_ = $state(), step = $state.raw(null); // step: what a step with a key would run
  const yours = $derived(is?.how === 'answered' || is?.how === 'in the chat');
  // What Agenity does by itself it does for each answer but the last, which is the no.
  const yes = $derived(['approval', 'news'].includes(kind) && yours && !!is.chose?.length && (kind === 'news' ? true : is.over === 'rule' ? is.chose[0] !== is.choices?.at(-1) : is.chose[0] === is.choices?.[0]));
</script>

{#snippet line(l)}
  <li class:me={l.me}>
    <p class="by">{l.me ? t.yours : calledOf(l.from)}, {whenWas(l.at)}</p>
    {#if l.me}<p class="mine">{l.text}</p>{:else}<Words text={l.text} by={l.from} />{/if}
    {#if l.why}<p class="wrong">{w.chat.notSent(l.why)} <Button quiet onclick={() => sendsAgain(l.id)}>{w.chat.again}</Button> <Button quiet onclick={() => throwAway(l.id)}>{w.chat.drop}</Button></p>
    {:else if l.noLine}<p class="soft">{w.chat.waitsForLine} <Button quiet onclick={() => throwAway(l.id)}>{w.chat.drop}</Button></p>{/if}
  </li>
{/snippet}

<Side open {title} {kicker} {onclose}>
  <div class="item" bind:this={whole} data-testid="in-item" data-kind={kind}>
    {#if !is && no?.status === 404}<Empty title={t.gone}>{t.goneWhy}{#snippet action()}<Button onclick={onclose}>{t.toList}</Button>{/snippet}</Empty>
    {:else if !is && no}<Trouble title={t.troubleOne} why={no.message} onagain={() => watch.again()} />
    {:else if !is}<Waiting what={t.thing} rows={3} />
    {:else}
      {#if is.project || ticket}
        <p class="of">{#if is.project}<span><ProjectMark name={is.project} />{projectName(is.project)}</span>{/if}{#if ticket}<a {...ticket}>{t.ticket(is.ticket)}{#if is.ticket_title}&nbsp;{inOneLine(is.ticket_title, 80)}{/if}</a>{/if}</p>
      {/if}
      {#if is.question}
        {#if inOneLine(is.question, 1e6) !== is.title}<div class="asked"><p class="by">{t.youAsked(whenWas(is.asked))}</p><p>{is.question}</p></div>{/if}
        <h3>{t.theAnswer}</h3>
      {/if}
      {#if more}<div class="text"><Words text={more} by={from} /></div>{/if}
      {#if is.why}<p><b>{t.why4}</b> {is.why}</p>{/if}
      {#if is.meanwhile && acts}<p><b>{t.untilThen}</b> {is.meanwhile}</p>{/if}
      {#if is.facts?.length}<dl aria-label={t.facts}>{#each is.facts as f, i (i)}<div class:warns={f.warns}><dt>{f.name}</dt><dd>{#if f.rows}<dl class="rows">{#each f.rows as r, n (n)}<div><dt>{r.name}</dt><dd>{r.text}</dd></div>{/each}</dl>{:else}{f.text}{/if}</dd></div>{/each}</dl>{/if}
      {#if is.run}<StepProgram id={is.run} bind:of={step} />{/if}
      {#if opens.length || (is.files?.length && form !== 'keep') || is.artifact || (is.plan && hasPlan(from))}
        <div class="does">
          {#each opens as { to: it, work } (it)}<Button {...(work ? { onclick: () => page.showsWork(work) } : { href: it, target: '_blank', rel: 'noopener noreferrer' })}>{w.home.open(it)}</Button>{/each}
          {#if is.artifact?.id}<Button href={to('library', 'artifacts', is.artifact.id)}>{t.inLibrary}</Button>{/if}
          {#if is.files?.length && form !== 'keep'}<Button onclick={() => { large = true; }}>{w.home.files(is.files.length)}</Button>{/if}
          {#if is.plan && hasPlan(from)}<Button onclick={() => readPlan(from)}>{w.home.readPlan}</Button>{/if}
        </div>
      {/if}

      {#if form === 'keep'}
        <Look l={{ id: is.id, text: is.text, files: is.files, ended: is.ended, how: is.how, where: is.kept, link: is.link }} onkept={() => { watch.again(); onnews(); }} />
      {:else if mine && !is.answer && is.state !== 'answered'}
        <ol class="steps">
          <li class="past">{t.steps.you()}, {thenWas(is.at)}</li>
          <li class:past={is.got}>{is.got ? t.got(who, thenWas(is.got)) : t.notGot(who)}</li>
          {#if is.state === 'gone'}<li>{t.noAnswer}</li>
          {:else}
            {#if is.on}<li>{t.worksOn(t.ticket(is.on.ticket), is.on.title)}</li>{:else if is.step}<li>{inOneLine(is.step, 200)}</li>{/if}
            <li>{is.about ? t.aboutThen(whenIs(is.about)) : t.notMeasured}</li>
          {/if}
        </ol>
        {#if is.state !== 'gone'}<p class="soft">{t.comesHere}</p>{/if}
      {:else if sent}
        <div class="panel" role="status" tabindex="-1">
          <p><b>{t.youSaid(sent.body)}</b></p>
          {#if sent.noLine}<p>{t.noLine} <Button quiet onclick={() => throwAway(sent.id)}>{t.notSent}</Button></p>{:else}<p class="soft">{t.sends}</p>{/if}
        </div>
      {:else if acts || offers}
        <Answers bind:this={form_} {is} bind:typed={own.value} {ticket} onsent={() => { wrong = ''; }} />
        {#if is.run && step?.same}<StepYes {is} of={step} onno={(text) => form_.gives({ choices: [is.choices[1]], text }, `${is.choices[1]}: ${text}`, text)} onsent={() => { watch.again(); onnews(); }} />{/if}
      {:else if is.ended && kind !== 'answer'}
        <div class="panel" role="status" tabindex="-1" data-testid="in-said">
          {#if yours}
            <p><b>{t.youSaid(is.said)}</b></p>
            {#if is.trouble}<p class="wrong">{is.trouble}</p>{:else if is.run}<p>{yes ? w.steps.saidYes : w.steps.saidNo}</p>{:else if is.came}<p>{is.came}</p>{:else if is.did}<p>{t.isDone}</p>{:else if yes && is.over === 'rule'}<p>{t.isBeingDone}</p>
            {:else if is.how === 'answered' && !mine}<p>{(kept?.missed ? t.toldLater : t.told)(who)}</p>{/if}
          {:else}<p><b>{t.over[is.how] ?? t.over['']}</b></p>{#if is.said}<p>{is.said}</p>{/if}{/if}
        </div>
      {/if}
      {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}

      {#if acts && !sent}
        <p class="soft">{is.holds ? t.waits(is.holds.tickets, is.holds.points) : is.over === 'acp' ? t.standsStill(who) : t.waitsNot} {is.due ? t.needed(whenIs(is.due)) : ''}</p>
        {#if is.later}<p class="soft">{t.putOff(whenIs(is.later))} <Button quiet busy={busy === 'later'} onclick={() => later('')}>{t.now}</Button></p>
        {:else}<div><Button sign="calendar" busy={busy === 'later'} label={t.laterUntil(t.tomorrow8)} onclick={() => later(tomorrowMorning())}>{t.tomorrow8}</Button></div>{/if}
      {/if}

      {#if said.length}<section aria-label={t.thread}><ul class="thread" role="list">{#each said as l (l.id)}{@render line(l)}{/each}</ul></section>{/if}
      {#if talks}<SayBox bind:value={own.value} label={words ? t.mineHere : t.back} placeholder={words ? t.mineHere : t.backHere} onsend={say} testid="in-say" />
      {:else if acts && !sent && !is.back && ['yes', 'keep'].includes(form) && is.over !== 'rule'}<p class="soft">{t.nobodyBack}</p>{/if}

      <Fold title={t.path} open={way} onopen={(o) => { way = o; }}>
        <ol class="path">{#each is.path as s, i (i)}<li><time datetime={s.at}>{whenWas(s.at)}</time><span>{s.what === 'over' ? t.over[s.who] ?? t.over[''] : t.steps[s.what]?.(s.who ? calledOf(s.who) : t.yours) ?? s.what}</span></li>{/each}</ol>
        <p class="soft">{t.because[kind]} {t.rule}</p>
      </Fold>
    {/if}
  </div>
</Side>
{#if large}<Shown title={inOneLine(is.title, 80)} files={is.files} at={`/api/v1/for-you/${encodeURIComponent(id)}/files/`} onclose={() => { large = false; }} />{/if}

<style>
  .item { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s3); overflow-wrap: anywhere; }
  .of { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--s4); color: var(--soft); font-size: var(--small); }
  .of span { display: inline-flex; align-items: center; gap: 6px; }
  .of a { display: inline-flex; align-items: center; min-height: var(--size-tap); color: var(--ink); text-underline-offset: 3px; }
  h3 { font-size: var(--text); }
  .asked { padding-inline-start: var(--s3); border-inline-start: 4px solid var(--line); }
  .by, .soft { color: var(--soft); font-size: var(--small); }
  .text { max-width: 44rem; }
  dl { display: grid; gap: 0; margin: 0; border-block-start: 1px solid var(--line); }
  dl > div { display: grid; grid-template-columns: minmax(6rem, 30%) minmax(0, 1fr); gap: var(--s3); padding-block: var(--s2); border-block-end: 1px solid var(--line); }
  dt { color: var(--soft); }
  dd { margin: 0; white-space: pre-line; }
  .rows { gap: var(--s1); border: 0; }
  .rows > div { padding: 0; border: 0; }
  .rows dd { white-space: pre-wrap; }
  .warns :is(dt, dd) { color: var(--red); font-weight: var(--w-strong); }
  .does { display: flex; flex-wrap: wrap; gap: var(--s2); }
  .panel { outline: 0; display: grid; gap: var(--s1); padding: var(--s3) var(--s4); border-radius: var(--round); background: var(--tint); }
  .wrong { color: var(--red); font-weight: var(--w-strong); }
  .steps { display: grid; gap: var(--s2); margin: 0; padding: 0; list-style: none; }
  .steps li { position: relative; padding-inline-start: var(--s5); }
  .steps li::before { content: ''; position: absolute; inset-block-start: 6px; inset-inline-start: 2px; width: 10px; height: 10px; box-sizing: border-box; border: 2px solid var(--edge); border-radius: 50%; }
  .steps .past::before { border-color: var(--good); background: var(--good); }
  .thread { display: grid; gap: var(--s3); margin: 0; padding: 0; list-style: none; }
  .thread .me { padding: var(--s2) var(--s3); border-radius: var(--round); background: var(--tint); }
  .mine { white-space: pre-wrap; }
  .path { display: grid; gap: var(--s2); margin: 0 0 var(--s3); padding: 0; list-style: none; }
  .path li { display: grid; grid-template-columns: 8.5rem minmax(0, 1fr); gap: var(--s3); }
  time { color: var(--soft); font-size: var(--small); }
</style>
