<!--
  Conversation: what the person and one agent wrote each other, and the box to write in. The
  person stands on the right and the agent on the left, so that one look tells who said what.
  What the agent does meanwhile is one quiet line that leads to its terminal.

  Props:
    chat      of GET /api/v1/chats
    session   the agent as GET /api/v1/sessions has it, or undefined
    helpers   the chats of those who work in its project while it is the lead
    back      shows the way to the list
    elsewhere there is something new in another one
    corner    a snippet in the corner of the head, where there is no list to go back to
    begins    the person came here to write: the box has the keyboard at once
    bare      the page says with whom it is, and a head of its own would say it twice
    onback, onwork   the person goes there
-->
<script>
  import { onMount, tick, untrack } from 'svelte';
  import { agentHalt, haltAdvice, restOf, timesHere } from '../../lib/agentHalt.js';
  import { NO_ANSWER } from '../../lib/answer.js';
  import { dayOf } from '../../lib/day.js';
  import { draft, hasThem, sends, sendsAgain, throwAway, unsent } from '../../lib/written.svelte.js';
  import { aloud } from '../../lib/aloud.svelte.js';
  import { chatAddress, chatOf, fullTitle, loadChats, messageFound, modelOf, ofTheProgram, onNews, page, runsOn, soughtMessage, titleOf, wholeTitle } from '../../lib/chats.svelte.js';
  import { seenItself } from '../../lib/itself.svelte.js';
  import { atWork, callAgent, isStopped } from '../../lib/lifecycle.js';
  import { stepOf } from '../../lib/continue.svelte.js';
  import AskFirst from '../ws/AskFirst.svelte';
  import TalkButtons from '../ws/TalkButtons.svelte';
  import { to as address } from '../../lib/here.svelte.js';
  import { inOneLine, takeBack } from '../../lib/home.svelte.js';
  import { hereWith } from '../../lib/inbox.svelte.js';
  import { known } from '../../lib/kept.svelte.js';
  import { isCut, line } from '../../lib/line.svelte.js';
  import { pauseOf, pausedSince } from '../../lib/pause.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { mayIn } from '../../lib/rights.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import Button from '../../parts/Button.svelte';
  import SayBox from '../../parts/SayBox.svelte';
  import TakeOver from '../project/TakeOver.svelte';
  import Rests from '../state/Rests.svelte';
  import Face from './Face.svelte';
  import Noted from './Noted.svelte';
  import Wave from './Wave.svelte';
  import Icon from '../Icon.svelte';
  import Words from './Words.svelte';

  let { chat, session, helpers = [], back = false, elsewhere = false, corner = null, begins = true, bare = false, onback = () => {}, onwork = () => {} } = $props();
  const name = untrack(() => chat.name); // another agent is another Conversation
  const t = w.chat;
  const title = $derived(titleOf(chat)), whole = $derived(wholeTitle(chat));
  const at = (what) => chatAddress(name, what);
  const paused = $derived(chat.itself ? null : pauseOf(chat.team));
  const comments = $derived(!!chat.team && !chat.itself && !mayIn(chat.team, 'work.order')); // they look at this project, and give nobody work

  const OF = `/chats/${encodeURIComponent(name)}/messages`;
  const inTalk = (got) => got?.filter((m) => !m.apart); // what came by itself, and what was said to it, stands in the Inbox alone (docs/adr/0065)
  let rows = $state.raw(inTalk(known(OF)?.value.messages) ?? null); // null before the first answer
  const mine = $derived(unsent(name).filter((m) => !rows?.some((r) => r.id === m.id)).map((m) => ({ ...m, by_person: true, answers: m.answers?.[0], unsent: m.why }))); // written here and not in the rows yet
  const said = $derived(aloud.said.filter((s) => s.to === name)); // the same of what the person says aloud
  let trouble = $state(''); // the messages cannot be read: gone as soon as they can
  let wrong = $state(''); // what came of a step of the person: it stays until their next one, whatever news comes
  const typed = draft(`to ${name}`);
  let paper = $state(), box = $state();
  let below = $state(true); // the newest message is in sight
  let fresh = $state(false); // something came while it was not
  let unnoted = $state(false); // the person speaks off the record, here and everywhere

  let left = false; // the person is elsewhere: what still comes is not in front of them
  async function load() {
    const all = await ask(OF).catch(() => null), got = all?.messages;
    if (left) return;
    if (!got) { trouble = NO_ANSWER; return; }
    trouble = '';
    unnoted = !!all.off;
    const newer = rows && inTalk(got).at(-1)?.id !== rows.at(-1)?.id;
    rows = inTalk(got);
    const there = (m) => got.some((g) => g.id === m.id);
    hasThem(got.map((g) => g.id));
    if (said.some(there)) aloud.said = aloud.said.filter((s) => s.to !== name || !there(s));
    if (newer && !below) fresh = true;
    read();
  }
  onMount(() => {
    load();
    const seen = () => read();
    document.addEventListener('visibilitychange', seen);
    const quiet = onNews(load);
    const here = { name, ids: () => new Set(rows?.map((r) => r.id)), load };
    aloud.boxes = [...aloud.boxes, here];
    if (begins && matchMedia('(pointer: fine)').matches && !(aloud.agent && aloud.hold)) box?.focus();
    const leaves = hereWith(name, () => aloud.agent === name);
    return () => { left = true; leaves(); aloud.boxes = aloud.boxes.filter((b) => b.load !== load); quiet(); document.removeEventListener('visibilitychange', seen); };
  });

  let turning = $state(false); // Agenity has not said yet that it is on, or over
  async function offRecord(off) {
    wrong = '';
    turning = true;
    try { await ask('/mine/off-the-record', 'PUT', { off }); await load(); } catch (e) { wrong = e.message; }
    turning = false;
  }

  // What the person has in front of them is read, on every device of theirs.
  let told = '';
  function read() {
    const last = rows?.filter((m) => !m.by_person).pop()?.at;
    if (!last || last === told || document.visibilityState !== 'visible') return;
    told = last;
    if (untrack(() => chat.unread)) fetch(at('read'), { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ at: last }) }).then(loadChats).catch(() => { told = ''; });
  }

  // What the person writes can be the answer to a question that is open here. The box says so before it is sent,
  // and one press changes it. While nobody has pressed, it is the only open one, unless they ask something.
  const open = $derived((chat.open || []).filter((q) => rows?.some((m) => isRow(m, q.id)) && !mine.some((m) => m.answers === q.id && !m.unsent)));
  // The last thing that was asked here. Its answers, where it has some, stand above the box: a tap says one.
  const asksNow = $derived(open.at(-1)), SAID = ['one', 'text'];
  const choices = $derived(asksNow?.kind === 'question' && !asksNow.proof && SAID.includes(asksNow.form || 'one') ? asksNow.choices || [] : []);
  // The one that is answered right here, in words or with a tap. Whatever has a form of its own has it in the Inbox.
  const inWords = $derived(asksNow?.kind === 'question' && !asksNow.proof && !asksNow.plan && (choices.length || (asksNow.form || 'text') === 'text') ? asksNow.id : '');
  let meant = $state(null); // the ID of the question that they chose, '' for none, null while they chose nothing
  const answers = $derived(open.find((q) => q.id === meant) || (meant === null && open.length === 1 && typed.value.trim() && !typed.value.trim().endsWith('?') ? open[0] : null));

  function write(body) {
    const is = choices.includes(body.trim()) ? asksNow : answers;
    const to = is ? [is.id] : open.length && meant === null ? null : []; // null: the box has asked, and they have not said it
    sends({ to: name, body: body.trim(), answers: to });
    meant = null;
    wrong = '';
    toEnd();
  }
  // The button that they pressed goes with it, and the keyboard does not.
  function without(id) { throwAway(id); if (matchMedia('(pointer: fine)').matches) box?.focus(); }

  function toEnd() { below = true; fresh = false; tick().then(() => { if (paper) paper.scrollTop = paper.scrollHeight; }); }
  function onscroll() {
    if (!paper) return; // the chat has just been closed
    below = paper.scrollHeight - paper.scrollTop - paper.clientHeight < 60;
    if (below) fresh = false;
  }
  const arrived = (m) => rows?.some((r) => r.id === m.id); // the news can bring a message before its own answer is here
  const all = $derived([...(rows || []), ...[...mine, ...said].filter((m) => !arrived(m)).sort((a, b) => (a.at < b.at ? -1 : 1))]);
  // From elsewhere on the page to one message: it comes into sight and stands out. Before the next line, which goes to the end.
  let sought = $state('');
  $effect(() => {
    const { name: whose, id } = soughtMessage();
    if (whose !== name || !rows) return;
    untrack(() => {
      messageFound();
      const m = all.find((o) => isRow(o, id));
      sought = m?.id || '';
      wrong = m ? '' : t.notThere;
      if (!m) return;
      below = false;
      tick().then(() => lookAt(m));
    });
  });
  $effect(() => { shown; works; kept; helpers.length; offers.length; live; if (untrack(() => below)) toEnd(); });

  // A message that belongs to an earlier one. When the person has written more since they asked, the answer stands under what they asked, and one
  // line stands where it came and leads there: nobody searches for it, and nobody misses it. What the person answers says to which question.
  const isRow = (m, id) => m.id === id || m.id === `alert:${id}`;
  const laid = $derived.by(() => {
    const under = new Map();
    const rows = all.map((m, i) => {
      const to = m.answers ? all.findIndex((o) => isRow(o, m.answers)) : -1;
      if (to < 0 || to >= i - 1) return m;
      const q = all[to];
      if (all.slice(to + 1, i).every((o) => !o.by_person && o.answers === m.answers)) return m;
      if (m.by_person || !q.by_person || !all.slice(to + 1, i).some((o) => o.by_person)) return { ...m, about: q };
      under.set(q.id, [...(under.get(q.id) || []), { ...m, late: new Date(m.at) - new Date(q.at) }]);
      return { id: `to ${m.id}`, at: m.at, leads: m, about: q };
    });
    return { rows, under };
  });

  // One heading for each day, and the time under the last of what one wrote at once.
  const AT_ONCE = 5 * 60 * 1000;
  const shown = $derived(laid.rows.flatMap((m, i) => {
    const now = new Date(m.at), p = laid.rows[i - 1], q = laid.rows[i + 1];
    const same = (o) => o && !o.leads && !ofTheProgram(o) && !!o.by_person === !!m.by_person && o.by === m.by && Math.abs(new Date(o.at) - now) < AT_ONCE;
    const time = (at) => new Date(at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
    return [{ ...m, day: !p || new Date(p.at).toDateString() !== now.toDateString() ? dayOf(now) : '', first: !same(p), last: !same(q), time: time(m.at) },
      ...(laid.under.get(m.id) || []).map((a) => ({ ...a, first: true, last: true, time: time(a.at) }))];
  }));
  function lookAt(m) {
    const it = document.getElementById(`m-${m.id}`);
    it?.scrollIntoView({ block: 'center' });
    it?.focus({ preventScroll: true });
  }
  /** What of this message waits for the person: itself, or the first of those that came with it and have no message of their own (docs/adr/0057). */
  const waitsOf = (m) => (m.item && !m.item.ended && ['question', 'approval', 'task', 'look'].includes(m.item.kind) ? m.item : (m.more || []).find((q) => !q.ended));
  let undone = $state({}); // the decision that they take back → what came of it
  async function undo(id) {
    undone = { ...undone, [id]: { goes: true } };
    undone = { ...undone, [id]: { no: await takeBack(id) } };
    load();
  }

  // Nobody is at work on what never reached them, and without a line nobody knows.
  const hears = $derived(!line.away && !all.at(-1)?.unsent && !mine.some((m) => m.noLine));
  // One that cannot go on now does not work on it. What the person has just said is kept, and stands there with the reason.
  const rest = $derived(restOf(session)), rests = $derived(rest ? [rest] : []);
  const works = $derived(hears && !rest && (chat.state === 'works' || atWork(session)));
  const lastIsTheirs = $derived(!!words.at(-1)?.by_person);
  const kept = $derived(hears && !!rest && lastIsTheirs && !mine.length && !said.length);
  // Agenity writes when somebody has said something. Before the first word nothing moves here.
  const writes = $derived(works && !!chat.itself && all.some((m) => m.by_person));
  const off = $derived(!!session && isStopped(session));
  let starts = $state('');
  let asking = $state(null); // a question that stands open, as AskFirst wants it
  async function start(all = {}) {
    starts = t.starting;
    starts = await callAgent(name, 'start', { anyway: all.anyway, ask: (q) => { asking = { ...q, onyes: () => { asking = null; start({ anyway: q.anyway }); } }; } });
    loadChats();
  }

  const model = $derived(modelOf(session));
  const speaks = $derived(aloud.agent === name && !aloud.live);
  // The live conversation is this one, dark and large (docs/adr/0034): the newest words are read from afar, and nothing of it lies over another view.
  const live = $derived(aloud.live && aloud.agent === name);
  const words = $derived(all.filter((m) => !ofTheProgram(m)));
  const newest = $derived(live && words.at(-1)?.body.length <= 280 ? words.at(-1).id : '');
  // What one would say often. Where a question waits its answers come first, and what was said a moment ago is not offered again.
  const offers = $derived.by(() => {
    const last = words.at(-1), of = t.offers;
    if (choices.length && !live && !off) return choices;
    if (!last || live || open.length || off || chat.why || ['starts', 'off'].includes(chat.state) || agentHalt(session)) return [];
    const said = words.filter((m) => m.by_person).slice(-2).map((m) => m.body.trim()), ask = [of.how, of.next, of.fresh];
    const answers = !last.by_person && (last.kind ?? 'answer') === 'answer' && said.at(-1)?.endsWith('?') && !ask.includes(said.at(-1));
    return [answers && of.ticket, ...ask].filter((s) => s && !said.includes(s)).slice(0, 3);
  });
  const talk = () => (speaks ? aloud.stop() : aloud.start(name, rows, fullTitle(chat)));
</script>

<section class="conversation" class:live data-on={live ? 'night' : undefined} aria-label={t.with(chat.itself ? 'Agenity' : name, title !== name && chat.team)} data-testid="conversation">
  {#if bare}<h2 class="heard">{whole}</h2>{:else}<header class:cornered={!!corner}>
    {#if back}<button class="back" type="button" aria-label={elsewhere ? w.frame.allTalksNew : w.frame.allTalks} onclick={onback}><Icon name="back" size={22} />{#if elsewhere}<i></i>{/if}</button>{/if}
    <Face {chat} />
    <div class="who">
      <h2>{whole}</h2>
      <p title={chat.itself ? runsOn(chat) : undefined}>{chat.itself ? runsOn(chat) || t.above : [whole === title && projectName(chat.team), model].filter(Boolean).join(' · ')}</p>
    </div>
    {#if !chat.itself || seenItself()}<Button quiet onclick={() => onwork(name)}>{t.seeWork}</Button>{/if}
    {@render corner?.()}
  </header>{/if}

  <div class="paper" bind:this={paper} {onscroll} role="log" aria-label={t.messages}>
    <div class="column">
      {#if rows && !all.length && chat.itself}
        <div class="hello">
          <Face {chat} size={56} />
          <h3>{t.hello}</h3>
          <p>{t.helloWhy}</p>
          {#each t.hellos as h (h.name)}<Button onclick={() => { typed.value = h.says ?? h.name; box?.focus(); }}>{h.name}</Button>{/each}
        </div>
      {:else if rows && !all.length}
        <p class="empty">{t.empty(title === name ? title : t.theLead)}</p>
      {:else if !rows && line.cut}
        <p class="empty" role="status">{w.parts.comes}</p>
      {/if}
      {#each shown as m (m.id)}
        {#if m.day}<p class="day">{m.day}</p>{/if}
        {#if m.leads}
          <p class="to"><Button quiet sign="send" onclick={() => lookAt(m.leads)} data-testid="answered-above">{t.answeredAbove(title, inOneLine(m.about.body, 60))}</Button></p>
        {:else if ofTheProgram(m)}
          <p class="shift" data-testid="shift-line">{timesHere(m.body)}</p>
        {:else}
          {@const waits = waitsOf(m)}
          <!-- While somebody speaks a reader of the screen is silent: it says the message when it is one. -->
          <article id={`m-${m.id}`} tabindex="-1" class:person={m.by_person} class:other={m.by} class:first={m.first} class:late={m.late !== undefined} class:waits={m.waits || m.says} class:sought={m.id === sought} class:newest={m.id === newest} aria-hidden={m.says || undefined} data-testid={m.says ? 'saying' : 'message'}>
            {#if m.late !== undefined}<p class="by">{t.late(title, m.late)}</p>
            {:else if m.id === newest}<p class="by">{m.by_person ? m.by || t.you : title}</p>
            {:else if m.by && m.first}<p class="by">{m.by}</p>{:else}<span class="heard">{m.by_person ? m.by || t.you : title}:</span>{/if}
            {#if m.about}<button type="button" class="about" title={t.goTo} onclick={() => lookAt(m.about)}>{inOneLine(m.about.body, 90)}</button>{/if}
            {#if t.kinds[m.kind]}<p class="kind" class:needs={m.kind === 'question' && !m.item?.ended} data-kind={m.kind}>{t.kinds[m.kind]}</p>{/if}
            {#if m.by_person}<div class="bubble">{m.body}</div>{:else}<Words text={m.body} repo={m.repo} by={name} />{/if}
            {#if waits}
              <!-- It is only talked about here: what has a form of its own, and what is not the last that was asked, is answered in the Inbox. -->
              {#if waits.id !== inWords}<Button quiet href={address('inbox', 'open', waits.id)}>{waits.kind === 'look' ? t.lookOnHome : t.onHome}</Button>{/if}
            {:else if m.item && ['question', 'approval', 'task'].includes(m.item.kind)}
              <!-- Wherever it was answered, it says so itself, unless the answer stands right under it. -->
              {@const next = all[all.findIndex((o) => o.id === m.id) + 1]}
              {#if !['answered', 'in the chat'].includes(m.item.how)}<p class="over">{m.item.said || t.over}</p>
              {:else if !(next?.answers && isRow(m, next.answers))}<p class="over" data-testid="answered">{w.home.answered(inOneLine(m.item.said || '', 200))}</p>{/if}
            {:else if m.item?.kind === 'look'}<p class="over">{w.inbox.over[m.item.how] ?? w.inbox.over['']}</p>
            {:else if m.item?.kind === 'decision'}
              {#if m.item.ended}<p class="over">{t.tookBack}</p>
              {:else}
                <div class="undo"><Button busy={undone[m.item.id]?.goes} onclick={() => undo(m.item.id)}>{undone[m.item.id]?.goes ? w.home.takesBack : w.home.takeBack}</Button></div>
                {#if undone[m.item.id]?.no}<p class="over" role="alert">{undone[m.item.id].no}</p>{/if}
              {/if}
            {/if}
            {#if m.why}
              <p class="wrong">{t.notSent(m.why)} <Button quiet onclick={() => sendsAgain(m.id)}>{t.again}</Button> <Button quiet onclick={() => without(m.id)}>{t.drop}</Button></p>
            {:else if m.noLine}
              <p class="over">{t.waitsForLine} <Button quiet onclick={() => without(m.id)}>{t.drop}</Button></p>
            {:else if m.unsent}
              <p class="wrong">{t.notSent(m.unsent)}
                <Button quiet onclick={() => aloud.again(said.find((x) => x.id === m.id))}>{m.untried ? t.send : t.again}</Button> <Button quiet onclick={() => aloud.forget(m)}>{t.drop}</Button></p>
            {:else if m.missed && m.later}<p class="over">{t.soonAsItRuns}</p>
            {:else if m.missed}<p class="wrong">{t.missed}</p>
            {:else if m.last}<time datetime={m.at} title={new Date(m.at).toLocaleString()}>{m.time}</time>{/if}
            {#if m.by_person && !m.says && !m.waits}<Noted all={m.noted} not={m.not_noted} body={m.body} onchanged={load} />{/if}
            {#if m.at_once}
              <!-- They have asked somebody who is at work: Agenity says at once what it knows, and the answer comes later. -->
              <div class="at-once" data-testid="at-once">
                <p class="kind">{t.atOnce}</p>
                <p>{m.at_once.text}</p>
                {#if m.at_once.by && !all.some((o) => o.answers === m.id)}<p class="soft">{t.later(title)}</p>{/if}
              </div>
            {/if}
          </article>
        {/if}
      {/each}
      {#if kept}<div class="kept" data-testid="kept"><p>{t.kept}</p><Rests {rests} /></div>{/if}
      {#if writes}
        <p class="works" data-testid="at-work"><i></i><i></i><i></i><span class="heard">{t.writes}</span></p>
      {:else if works && !chat.itself}
        <button class="works" type="button" title={t.seeWhat} onclick={() => onwork(name)} data-testid="at-work"><i></i><i></i><i></i> {t.works}</button>
      {:else if helpers.length && hears}
        <button class="works" type="button" title={t.seeWhat} onclick={() => onwork(helpers[0].name)} data-testid="helpers-at-work"><i></i><i></i><i></i> {t.helpers(helpers.length)}</button>
      {/if}
    </div>
  </div>

  <footer>
    {#if fresh}<div class="newer"><Button full sign="down" onclick={toEnd}>{t.newer}</Button></div>{/if}
    {#if chat.state === 'starts'}<p class="note" role="status">{t.starts}</p>
    {:else if chat.state === 'off'}<p class="note" role="status">{t.off(chat.why)}</p>
    {:else if session?.continues}<p class="note" role="status">{stepOf(session)}.</p>
    {:else if chat.why}<p class="note" role="status">{chat.why} <Button quiet onclick={start}>{t.startAgain}</Button> {starts}</p>
    {:else if off}<p class="note">{t.stopped(title)} <Button quiet onclick={start}>{t.start}</Button> {starts}</p>
    {:else if rest}{#if !lastIsTheirs}<div class="note"><Rests {rests} /></div>{/if}
    {:else if agentHalt(session)}<p class="note">{haltAdvice(session)}</p>{/if}
    {#if paused && !comments}<p class="note" role="status" data-testid="paused">{pausedSince(paused)}. {w.agents.waitsFor}</p>{/if}
    {#if unnoted}<p class="note" role="status" data-testid="off-the-record">{w.mine.offHere} <Button quiet onclick={() => offRecord(false)}>{w.mine.offEnds}</Button></p>{/if}
    {#if asking}<AskFirst {...asking} onno={() => (asking = null)} />{/if}
    {#if trouble || wrong}<p class="wrong" role="status">{trouble || wrong}</p>{/if}
    {#if aloud.agent && aloud.agent !== name}
      <p class="note" role="status">{t.speaksWith(fullTitle(chatOf(aloud.agent) ?? { name: aloud.agent }))}
        {#if aloud.live}<Button quiet onclick={() => aloud.start(name, rows, fullTitle(chat), { live: true, goesOn: true })}>{t.speakHere}</Button>{:else}<Button quiet onclick={() => aloud.stop()}>{w.parts.stop}</Button>{/if}</p>
    {/if}
    {#each aloud.lines as l (l.text)}
      <p class="note" role="status" data-testid="talk-line">{l.text} {#if l.close}<Button quiet onclick={l.close}>{w.parts.close}</Button>{:else if l.voice}<Button quiet href={address('me', 'voice')}>{w.aloud.toVoice}</Button>{/if}</p>
    {/each}
    {#each new Set(aloud.said.filter((s) => s.unsent && s.to !== name).map((s) => s.to)) as to (to)}
      <p class="note" role="status" data-testid="talk-line">{t.notSentTo(fullTitle(chatOf(to) ?? { name: to }))} <Button quiet onclick={() => page.turnsTo(to)}>{t.look}</Button></p>
    {/each}
    {#if answers}
      <p class="answers one" data-testid="chat-answers"><span>{t.answers(inOneLine(answers.text, 80))}</span> <Button sign="close" label={t.answersNot} onclick={() => { meant = ''; box?.focus(); }} /></p>
    {:else if open.length && typed.value.trim()}
      <p class="answers" data-testid="chat-answers"><span>{t.answersWhich}</span> {#each open.slice(0, 3) as q (q.id)}<Button onclick={() => { meant = q.id; box?.focus(); }}>{inOneLine(q.text, 44)}</Button>{/each}</p>
    {/if}
    {#if live}<Wave does={aloud.does} level={aloud.level} />{/if}
    {#if comments}<p class="note" data-testid="only-looks">{w.people.inProject.onlyLooks} <Button quiet onclick={() => page.showsRoom(chat.team)}>{w.people.inProject.comment}</Button></p>
    {:else if session?.works_for || session?.works_for_all}<div class="note"><TakeOver agent={name} says={session.works_for_all ? w.people.inProject.worksForAll(title) : w.people.inProject.worksFor(title, session.works_for)} /></div>
    {:else}<SayBox {offers} bind:value={typed.value} bind:element={box} label={t.to(whole)} placeholder={(aloud.agent === name && aloud.says) || t.write} testid="chat"
      onsend={write} onstop={aloud.speaks ? () => aloud.quiet() : undefined} stopLabel={t.stopReading} stopTitle={t.stopReadingKey} {voice} />{/if}
    {#if !aloud.listens && aloud.reads}<Button quiet aria-pressed={speaks} onclick={talk} data-testid="talk-aloud">{t.readAloud}</Button>{/if}
  </footer>
</section>

{#snippet voice()}
  <Button sign="unseen" label={w.mine.off} title={unnoted ? w.mine.offEnds : `${w.mine.off}. ${w.mine.offHow}`} aria-pressed={unnoted} busy={turning} onclick={() => offRecord(!unnoted)} data-testid="unseen" />
  {#if aloud.listens}<TalkButtons {chat} {rows} />{/if}
{/snippet}

<style>
  .conversation { position: relative; display: flex; flex-direction: column; min-width: 0; min-height: 0; height: 100%; background: var(--ground); }
  header { flex: 0 0 auto; display: flex; align-items: center; gap: var(--s3); min-height: 60px; padding: var(--s2) var(--side); border-bottom: 1px solid var(--line); }
  .cornered { padding-inline-end: calc(var(--side) + 42px); }
  header > :global(.button) { flex: 0 0 auto; font-size: var(--small); }
  .who { flex: 1; min-width: 0; line-height: 1.3; }
  h2 { font-size: var(--text); }
  .who p { font-size: var(--small); color: var(--soft); }
  h2 { display: -webkit-box; overflow: hidden; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow-wrap: anywhere; }
  .who p { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .back { position: relative; flex: 0 0 auto; display: grid; place-items: center; width: var(--size-tap); height: var(--size-tap); margin-inline-start: -12px; border: 0; background: none; cursor: pointer; }
  .back i { position: absolute; inset-block-start: 6px; inset-inline-end: 4px; width: 10px; height: 10px; border-radius: 50%; background: var(--ink); }

  .paper { position: relative; flex: 1; min-height: 0; overflow-y: auto; overscroll-behavior: contain; }
  .column { max-width: 47rem; margin: 0 auto; padding: var(--s4) var(--side) var(--s5); }
  .empty { margin-top: 22vh; text-align: center; color: var(--soft); }
  .hello { display: grid; justify-items: start; gap: var(--s2); max-width: 26rem; margin: 10vh auto 0; }
  .hello h3 { margin-top: var(--s2); font-size: var(--title); }
  .hello p { margin-bottom: var(--s3); color: var(--soft); }
  .day { margin: var(--s5) 0 var(--s3); padding-bottom: var(--s1); border-bottom: 1px solid var(--line); font-size: var(--small); font-weight: var(--w-strong); color: var(--soft); }
  .day:first-child { margin-top: 0; }
  .shift { margin: var(--s4) 0; font-size: var(--small); color: var(--soft); }
  article { margin-top: var(--s2); outline-offset: 4px; }
  article:focus:not(:focus-visible) { outline: 0; }
  article.first { margin-top: var(--s4); }
  article.person { display: flex; flex-direction: column; align-items: flex-end; }
  article.sought { padding: var(--s2) var(--s3); margin-inline: calc(-1 * var(--s3)); background: var(--sun-wash); box-shadow: inset 4px 0 0 var(--sun); outline: none; }
  :global([dir='rtl']) article.sought { box-shadow: inset -4px 0 0 var(--sun); }
  .bubble { max-width: min(86%, 36rem); padding: 10px 14px; border-radius: 18px; border-end-end-radius: 2px; background: var(--tint); white-space: pre-wrap; overflow-wrap: anywhere; }
  .waits .bubble { opacity: 0.75; }
  time { display: block; margin-top: 2px; font-size: var(--tiny); color: var(--soft); }
  .other .bubble { background: var(--ground); box-shadow: inset 0 0 0 1px var(--edge); }
  /* The answer to what stands above it, which came when more had been written. */
  .late { margin-top: var(--s3); padding-top: var(--s2); border-top: var(--size-stroke) solid var(--ink); }
  .to { margin-top: var(--s4); font-size: var(--small); }
  .by, .kind { margin-bottom: 2px; font-size: var(--small); font-weight: var(--w-strong); color: var(--soft); }
  .kind.needs { color: var(--red); }
  .about { display: block; max-width: min(86%, 36rem); min-height: var(--size-tap); padding: 0; padding-inline-start: var(--s3); border: 0; border-inline-start: 4px solid var(--line); background: none; font-size: var(--small); text-align: start; color: var(--soft); overflow-wrap: anywhere; cursor: pointer; }
  @media (hover: hover) { .about:hover { color: var(--ink); } }
  .at-once { align-self: flex-start; max-width: min(92%, 38rem); margin-top: var(--s3); padding: var(--s2) var(--s4) var(--s3); border-inline-start: 6px solid var(--sun); background: var(--tint); overflow-wrap: anywhere; }
  .at-once .soft { margin-top: var(--s1); font-size: var(--small); color: var(--soft); }
  .kept { margin-top: var(--s4); padding: var(--s2) var(--s4) var(--s3); border-inline-start: 4px solid var(--edge); background: var(--tint); font-size: var(--small); }
  .kept > p { margin-bottom: 2px; font-weight: var(--w-strong); }
  .over, .wrong { margin-top: var(--s1); font-size: var(--small); color: var(--soft); }
  .wrong { color: var(--red); }
  .undo { margin-top: var(--s2); }
  .works { display: inline-flex; align-items: center; gap: 5px; min-height: var(--size-tap); margin-top: var(--s2); padding: 0; border: 0; background: none; font-size: var(--small); color: var(--soft); }
  button.works { cursor: pointer; }
  @media (hover: hover) { button.works:hover { color: var(--ink); } }
  .works i { width: 7px; height: 7px; border-radius: 50%; background: currentColor; animation: beat 1.2s infinite ease-in-out; }
  .works i:nth-child(2) { animation-delay: 0.16s; }
  .works i:nth-child(3) { animation-delay: 0.32s; margin-inline-end: 5px; }
  @keyframes beat { 0%, 70%, 100% { opacity: 0.3; } 35% { opacity: 1; } }
  @media (prefers-reduced-motion: reduce) { .works i { animation: none; } }

  footer { position: relative; flex: 0 0 auto; width: 100%; max-width: 47rem; margin: 0 auto; padding: 0 calc(var(--side) - 6px) var(--s4); }
  .newer { position: absolute; inset-inline: 0; bottom: calc(100% + var(--s2)); display: flex; justify-content: center; pointer-events: none; }
  .newer > :global(*) { pointer-events: auto; }
  .note { margin-bottom: var(--s2); padding: var(--s2) var(--s3); border-inline-start: 4px solid var(--edge); background: var(--tint); font-size: var(--small); overflow-wrap: anywhere; }
  footer > .wrong { margin-bottom: var(--s2); }
  .answers { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s1) var(--s2); margin-bottom: var(--s2); padding-inline-start: var(--s4); font-size: var(--small); color: var(--soft); }
  .answers.one { flex-wrap: nowrap; }
  .answers span { min-width: 0; overflow-wrap: anywhere; }
  .answers > :global(.button) { flex: 0 1 auto; }
  /* Live: what was said before stands back, and the newest words are large and stand alone. */
  .live { color-scheme: dark; }
  .live .paper { container-type: inline-size; }
  .live article:not(.newest) { color: var(--soft); }
  .live .newest { margin-top: var(--s5); align-items: flex-start; }
  .live .newest :is(.bubble, :global(.words)) { max-width: 100%; padding: 0; background: none; font-size: clamp(1.5rem, 6cqi, 2.125rem); font-weight: var(--w-strong); line-height: 1.25; text-wrap: pretty; }
  .live .newest.waits .bubble { opacity: 1; }
  @media (max-width: 719px) { footer { padding: 0 var(--s2) var(--s2); } }
</style>
