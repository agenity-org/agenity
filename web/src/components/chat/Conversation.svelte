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
    onback, onwork   the person goes there
-->
<script module>
  const drafts = new Map(); // what somebody began to write, by the name of the agent
</script>

<script>
  import { onMount, tick, untrack } from 'svelte';
  import { agentHalt, haltAdvice, timesHere } from '../../lib/agentHalt.js';
  import { NO_ANSWER } from '../../lib/answer.js';
  import { aloud } from '../../lib/aloud.svelte.js';
  import { asMessage, chatAddress, chatOf, fullTitle, loadChats, messageFound, modelOf, ofTheProgram, onNews, page, runsOn, soughtMessage, titleOf } from '../../lib/chats.svelte.js';
  import { seenItself } from '../../lib/itself.svelte.js';
  import { callAgent, isStopped } from '../../lib/lifecycle.js';
  import { stepOf } from '../../lib/continue.svelte.js';
  import AskFirst from '../ws/AskFirst.svelte';
  import TalkButtons from '../ws/TalkButtons.svelte';
  import { doneWith, inOneLine, onHome, saysTo, takeBack } from '../../lib/home.svelte.js';
  import { w } from '../../words/index.js';
  import Button from '../../parts/Button.svelte';
  import Look from '../home/Look.svelte';
  import Question from '../home/Question.svelte';
  import Face from './Face.svelte';
  import Noted from './Noted.svelte';
  import Icon from '../Icon.svelte';
  import Words from './Words.svelte';

  let { chat, session, helpers = [], back = false, elsewhere = false, corner = null, begins = true, onback = () => {}, onwork = () => {} } = $props();
  const name = untrack(() => chat.name); // another agent is another Conversation
  const title = $derived(titleOf(chat));
  const at = (what) => chatAddress(name, what);

  let rows = $state.raw(null); // null before the first answer
  let mine = $state([]); // written here and not in the rows yet
  const said = $derived(aloud.said.filter((s) => s.to === name)); // the same of what the person says aloud
  let trouble = $state('');
  let text = $state(drafts.get(name) || '');
  let paper = $state(), box = $state();
  let below = $state(true); // the newest message is in sight
  let fresh = $state(false); // something came while it was not

  async function load() {
    const r = await fetch(at('messages')).catch(() => null);
    const got = r?.ok ? (await r.json().catch(() => null))?.messages : null;
    if (!got) { trouble = NO_ANSWER; return; }
    trouble = '';
    const newer = rows && got.at(-1)?.id !== rows.at(-1)?.id;
    rows = got;
    const there = (m) => got.some((g) => g.id === m.id);
    mine = mine.filter((m) => !there(m));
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
    return () => { aloud.boxes = aloud.boxes.filter((b) => b.load !== load); quiet(); document.removeEventListener('visibilitychange', seen); };
  });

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
  const open = $derived(chat.open || []);
  let meant = $state(null); // the ID of the question that they chose, '' for none, null while they chose nothing
  const answers = $derived(open.find((q) => q.id === meant) || (meant === null && open.length === 1 && text.trim() && !text.trim().endsWith('?') ? open[0] : null));

  let n = 0;
  async function send(body, before, to = before?.answers ? [before.answers] : []) {
    if (!body.trim()) return;
    const m = { id: `mine-${++n}`, by_person: true, body: body.trim(), answers: to[0], at: new Date().toISOString(), waits: true, before: new Set(rows?.map((r) => r.id)) };
    mine = [...mine.filter((x) => x !== before), m];
    if (to[0]) saysTo(to[0], m.body);
    toEnd();
    const r = await fetch(at('messages'), { method: 'POST', headers: { 'content-type': 'application/json' }, body: asMessage(m.body, to) }).catch(() => null);
    const answer = await r?.json().catch(() => null);
    mine = mine.map((x) => (x.id !== m.id ? x : r?.ok ? { ...x, waits: false, id: answer?.id ?? x.id, missed: answer?.missed } : { ...x, waits: false, unsent: answer?.error || NO_ANSWER }));
    if (to[0] && !r?.ok) saysTo(to[0], '');
    load();
    if (to.length) loadChats();
  }
  function write() { const body = text, to = answers ? [answers.id] : []; if (!body.trim()) return; text = ''; meant = null; send(body, undefined, to); }
  $effect(() => { if (text) drafts.set(name, text); else drafts.delete(name); });

  function onkeydown(e) {
    if (e.key !== 'Enter' || e.shiftKey || e.isComposing || e.altKey || e.ctrlKey || e.metaKey) return;
    e.preventDefault(); // a phone has a button, and its Enter sends too, as in other chats
    write();
  }

  // The box grows with the text, as far as its style lets it. Empty it has one line: measured while
  // the page is still being laid out, its placeholder would stand in many short ones.
  $effect(() => { if (box) { box.style.height = 'auto'; if (text) box.style.height = `${box.scrollHeight}px`; } });

  function toEnd() { below = true; fresh = false; tick().then(() => { if (paper) paper.scrollTop = paper.scrollHeight; }); }
  function onscroll() {
    if (!paper) return; // the chat has just been closed
    below = paper.scrollHeight - paper.scrollTop - paper.clientHeight < 60;
    if (below) fresh = false;
  }
  // The news can bring a message before its own answer is here. Then it is in the rows already.
  const arrived = (m) => rows?.some((r) => r.id === m.id || (m.waits && r.by_person && !r.by && r.body === m.body && !m.before?.has(r.id)));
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
      if (!m) { trouble = w.chat.notThere; return; }
      below = false;
      tick().then(() => { lookAt(m); document.getElementById(`m-${m.id}`)?.focus({ preventScroll: true }); });
    });
  });
  $effect(() => { shown; works; helpers.length; if (untrack(() => below)) toEnd(); });

  // One heading for each day, and the time under the last of what one wrote at once.
  const AT_ONCE = 5 * 60 * 1000;
  const shown = $derived(all.map((m, i) => {
    const t = new Date(m.at), p = all[i - 1], q = all[i + 1];
    const same = (o) => o && !ofTheProgram(o) && !!o.by_person === !!m.by_person && o.by === m.by && Math.abs(new Date(o.at) - t) < AT_ONCE;
    return { ...m, day: !p || new Date(p.at).toDateString() !== t.toDateString() ? dayOf(t) : '', first: !same(p), last: !same(q), time: t.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) };
  }));
  function dayOf(t) {
    const days = Math.round((new Date().setHours(0, 0, 0, 0) - new Date(t).setHours(0, 0, 0, 0)) / 864e5);
    return days === 0 ? 'Today' : days === 1 ? 'Yesterday' : t.toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long' });
  }
  const HELLO = ['How far are my projects?', 'Start a new project: ', 'I want to speak with a lead myself'];
  // A message that belongs to an earlier one says to which, unless it stands right under it.
  const isRow = (m, id) => m.id === id || m.id === `alert:${id}`;
  function about(m, i) {
    const to = m.answers && all.findIndex((o) => isRow(o, m.answers));
    return to >= 0 && to < i - 1 && all[to] || null;
  }
  const lookAt = (m) => document.getElementById(`m-${m.id}`)?.scrollIntoView({ block: 'center' });
  let undone = $state({}); // the decision that they take back → what came of it
  async function undo(id) {
    undone = { ...undone, [id]: { goes: true } };
    undone = { ...undone, [id]: { no: await takeBack(id) } };
    load();
  }

  const works = $derived(chat.state === 'works' || !!session && !session.exited && session.live !== false && session.idle_seconds < 6 && session.bytes_5m > 0);
  // Agenity writes when somebody has said something. Before the first word nothing moves here.
  const writes = $derived(works && !!chat.itself && all.some((m) => m.by_person));
  const off = $derived(!!session && isStopped(session));
  let starts = $state('');
  let asking = $state(null); // a question that stands open, as AskFirst wants it
  async function start(all = {}) {
    starts = 'Starting it …';
    starts = await callAgent(name, 'start', { anyway: !!all.anyway, ask: (q) => { asking = { ...q, onyes: () => { asking = null; start({ anyway: true }); } }; } });
    loadChats();
  }

  const model = $derived(modelOf(session));
  const speaks = $derived(aloud.agent === name && !aloud.live);
  const talk = () => (speaks ? aloud.stop() : aloud.start(name, rows, fullTitle(chat)));
  // Agenity is heard: then the button that sends makes it silent, unless something is written.
  const silences = $derived(aloud.speaks && !text.trim());
</script>

<section class="conversation" aria-label={`Your conversation with ${chat.itself ? 'Agenity' : chat.lead ? `the Tech Lead of ${chat.team}` : name}`} data-testid="conversation">
  <header class:cornered={!!corner}>
    {#if back}<button class="back" type="button" aria-label={elsewhere ? w.frame.allTalksNew : w.frame.allTalks} onclick={onback}><Icon name="back" size={22} />{#if elsewhere}<i></i>{/if}</button>{/if}
    <Face {chat} />
    <div class="who">
      <h2>{title}</h2>
      <p title={chat.itself ? runsOn(chat) : undefined}>{chat.itself ? runsOn(chat) || 'Above all your projects' : [chat.team, model].filter(Boolean).join(' · ')}</p>
    </div>
    {#if !chat.itself || seenItself()}<button class="look" type="button" onclick={() => onwork(name)}>See its work</button>{/if}
    {@render corner?.()}
  </header>

  <div class="paper" bind:this={paper} {onscroll} role="log" aria-label="Messages">
    <div class="column">
      {#if rows && !all.length && chat.itself}
        <div class="hello">
          <Face {chat} />
          <h3>What shall we do?</h3>
          <p>I know how far your projects are. What is for a lead, I pass on, and I tell you the answer.</p>
          <ul>
            {#each HELLO as words}<li><button type="button" onclick={() => { text = words; box?.focus(); }}>{words}</button></li>{/each}
          </ul>
        </div>
      {:else if rows && !all.length}
        <p class="empty">Say what you need. {chat.lead ? 'Your Tech Lead' : title} answers here.</p>
      {/if}
      {#each shown as m, i (m.id)}
        {#if m.day}<p class="day">{m.day}</p>{/if}
        {#if ofTheProgram(m)}
          <p class="shift" data-testid="shift-line">{timesHere(m.body)}</p>
        {:else}
          <!-- While somebody speaks a reader of the screen is silent: it says the message when it is one. -->
          {@const to = about(m, i)}
          <article id={`m-${m.id}`} class:person={m.by_person} class:other={m.by} class:first={m.first} class:waits={m.waits || m.says} class:sought={m.id === sought} tabindex={m.id === sought ? -1 : undefined} aria-hidden={m.says || undefined} data-testid={m.says ? 'saying' : 'message'}>
            {#if m.by && m.first}<p class="by">{m.by}</p>{:else}<span class="unseen">{m.by_person ? m.by || 'You' : title}:</span>{/if}
            {#if to}<button type="button" class="about" title={w.chat.goTo} onclick={() => lookAt(to)}>{inOneLine(to.body, 90)}</button>{/if}
            {#if w.chat.kinds[m.kind]}<p class="kind" data-kind={m.kind}>{w.chat.kinds[m.kind]}</p>{/if}
            {#if m.by_person}<div class="bubble">{m.body}</div>{:else}<Words text={m.body} repo={m.repo} by={name} />{/if}
            {#if m.item && !m.item.ended && ['question', 'look'].includes(m.item.kind) && (onHome.has(m.item.id) || onHome.reads)}
              <!-- Its card stands beside this, and one of them is enough. -->
              {#if m.item.kind === 'question' && doneWith(m.item.id)}<p class="over" role="status">{w.home.answered(doneWith(m.item.id))}</p>
              {:else if onHome.has(m.item.id) && !doneWith(m.item.id)}<button type="button" class="leads" onclick={() => onHome.leadsTo(m.item.id)}>{m.item.kind === 'look' ? w.chat.lookOnHome : w.chat.onHome}</button>{/if}
            {:else if m.item?.kind === 'question' && !m.item.ended}
              <Question q={m.item} onsent={load} />
            {:else if m.item?.kind === 'question'}
              <!-- Wherever it was answered, it says so itself, unless the answer stands right under it. -->
              {#if !['answered', 'in the chat'].includes(m.item.how)}<p class="over">{m.item.said || w.chat.over}</p>
              {:else if !(shown[i + 1]?.answers && isRow(m, shown[i + 1].answers))}<p class="over" data-testid="answered">{w.home.answered(inOneLine(m.item.said || '', 200))}</p>{/if}
            {:else if m.item?.kind === 'look'}
              <Look l={m.item} shows={!m.item.ended} onkept={load} />
            {:else if m.item?.kind === 'decision'}
              {#if m.item.ended}<p class="over">{w.chat.tookBack}</p>
              {:else}
                <div class="undo"><Button busy={undone[m.item.id]?.goes} onclick={() => undo(m.item.id)}>{undone[m.item.id]?.goes ? w.home.takesBack : w.home.takeBack}</Button></div>
                {#if undone[m.item.id]?.no}<p class="over" role="alert">{undone[m.item.id].no}</p>{/if}
              {/if}
            {/if}
            {#if m.unsent}
              <p class="wrong">Not sent. {m.unsent} {#if m.to}<button type="button" onclick={() => aloud.again(said.find((x) => x.id === m.id))}>{m.untried ? 'Send it' : 'Send it again'}</button> <button type="button" onclick={() => aloud.forget(m)}>Delete</button>{:else}<button type="button" onclick={() => send(m.body, mine.find((x) => x.id === m.id))}>Send it again</button>{/if}</p>
            {:else if m.missed && m.later}<p class="later">It gets this message as soon as it runs again.</p>
            {:else if m.missed}<p class="wrong">It did not get this message.</p>
            {:else if m.last}<time datetime={m.at} title={new Date(m.at).toLocaleString()}>{m.time}</time>{/if}
            {#if m.by_person && !m.says && !m.waits}<Noted all={m.noted} body={m.body} onchanged={load} />{/if}
            {#if m.at_once}
              <!-- They have asked somebody who is at work: Agenity says at once what it knows, and the answer comes later. -->
              <div class="at-once" data-testid="at-once">
                <p class="kind">{w.chat.atOnce}</p>
                <p>{m.at_once.text}</p>
                {#if m.at_once.by && !all.some((o) => o.answers === m.id)}<p class="soft">{w.chat.later(title)}</p>{/if}
              </div>
            {/if}
          </article>
        {/if}
      {/each}
      {#if writes}
        <p class="works" data-testid="at-work"><i></i><i></i><i></i><span class="unseen">Agenity writes</span></p>
      {:else if works && !chat.itself}
        <button class="works" type="button" title="See what it does" onclick={() => onwork(name)} data-testid="at-work"><i></i><i></i><i></i> Working on it</button>
      {:else if helpers.length}
        <button class="works" type="button" title="See what it does" onclick={() => onwork(helpers[0].name)} data-testid="helpers-at-work"><i></i><i></i><i></i> {helpers.length > 1 ? `${helpers.length} helpers are working on it.` : 'A helper is working on it.'}</button>
      {/if}
    </div>
  </div>
  {#if fresh}<button class="newer" type="button" onclick={toEnd}>New message ↓</button>{/if}

  <footer>
    {#if chat.state === 'starts'}<p class="note" role="status">Agenity is starting. You can write already.</p>
    {:else if chat.state === 'off'}<p class="note" role="status">Agenity cannot answer now: {chat.why}</p>
    {:else if session?.continues}<p class="note" role="status">{stepOf(session)}.</p>
    {:else if chat.why}
      <p class="note" role="status">{chat.why} <button type="button" onclick={start}>Start it again</button> {starts}</p>
    {:else if off}
      <p class="note">{title} is stopped and gets no messages. <button type="button" onclick={start}>Start it</button> {starts}</p>
    {:else if agentHalt(session)}<p class="note">{haltAdvice(session)}</p>{/if}
    {#if asking}<AskFirst {...asking} onno={() => (asking = null)} />{/if}
    {#if trouble}<p class="wrong" role="status">{trouble}</p>{/if}
    {#if aloud.agent && aloud.agent !== name}
      <p class="note" role="status">You are speaking with {fullTitle(chatOf(aloud.agent) ?? { name: aloud.agent })}. {#if aloud.live}<button type="button" onclick={() => aloud.start(name, rows, fullTitle(chat), { live: true, goesOn: true })}>Speak here instead</button>{:else}<button type="button" onclick={() => aloud.stop()}>Stop</button>{/if}</p>
    {/if}
    {#each aloud.lines as l (l.text)}
      <p class="note" role="status" data-testid="talk-line">{l.text} {#if l.close}<button type="button" onclick={l.close}>Close</button>{/if}</p>
    {/each}
    {#each new Set(aloud.said.filter((s) => s.unsent && s.to !== name).map((s) => s.to)) as to (to)}
      <p class="note" role="status" data-testid="talk-line">What you said to {fullTitle(chatOf(to) ?? { name: to })} was not sent. <button type="button" onclick={() => page.turnsTo(to)}>Look at it</button></p>
    {/each}
    {#if answers}
      <p class="answers one" data-testid="chat-answers"><span>{w.chat.answers(inOneLine(answers.text, 80))}</span> <button type="button" aria-label={w.chat.answersNot} title={w.chat.answersNot} onclick={() => { meant = ''; box?.focus(); }}><Icon name="close" size={16} /></button></p>
    {:else if open.length && text.trim()}
      <p class="answers" data-testid="chat-answers"><span>{w.chat.answersWhich}</span> {#each open.slice(0, 3) as q (q.id)}<button type="button" class="which" onclick={() => { meant = q.id; box?.focus(); }}>{inOneLine(q.text, 44)}</button>{/each}</p>
    {/if}
    <div class="box">
      <textarea bind:this={box} bind:value={text} {onkeydown} rows="1" aria-label={`Message to ${title}`} placeholder={(aloud.agent === name && aloud.says) || `Message ${chat.lead ? 'your Tech Lead' : title}`} data-testid="chat-box"></textarea>
      {#if aloud.listens}<TalkButtons {chat} {rows} />{/if}
      <button class="send" type="button" aria-label={silences ? 'Stop reading' : 'Send'} title={silences ? 'Stop reading (Esc)' : undefined} disabled={!silences && !text.trim()} onclick={() => (silences ? aloud.quiet() : write())} data-testid="chat-send">
        <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">{#if silences}<rect x="7" y="7" width="10" height="10" rx="1.5" fill="currentColor" />{:else}<path d="M12 19V5M5.5 11.5 12 5l6.5 6.5" />{/if}</svg>
      </button>
    </div>
    {#if !aloud.listens && aloud.reads}<button type="button" class="reads" aria-pressed={speaks} onclick={talk} data-testid="talk-aloud">Read answers aloud</button>{/if}
  </footer>
</section>

<style>
  .conversation { position: relative; display: flex; flex-direction: column; min-width: 0; min-height: 0; height: 100%; background: var(--calm-surface); color: var(--calm-fg); }
  header { flex: 0 0 auto; display: flex; align-items: center; gap: 0.75rem; padding: 0.7rem 1.1rem; border-bottom: 1px solid var(--calm-border); }
  .cornered { padding-inline-end: calc(var(--side) + 42px); }
  .who { flex: 1; min-width: 0; }
  h2 { margin: 0; font-size: 1rem; font-weight: 650; }
  .who p { margin: 0.1rem 0 0; font-size: 0.82rem; color: var(--calm-fg-muted); }
  h2, .who p { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  button { font: inherit; color: inherit; cursor: pointer; }
  button:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; }
  .look { flex: 0 0 auto; min-height: 36px; padding: 0 0.9rem; font-size: 0.86rem; border: 1px solid var(--calm-border-strong); border-radius: 18px; background: transparent; }
  .look:hover { background: var(--calm-chip); }
  .back { position: relative; flex: 0 0 auto; display: grid; place-items: center; width: 44px; height: 44px; margin-inline-start: -0.7rem; border: 0; background: transparent; }
  .back i { position: absolute; inset-block-start: 6px; inset-inline-end: 4px; width: 10px; height: 10px; border-radius: 50%; background: var(--ink); }

  .paper { flex: 1; min-height: 0; overflow-y: auto; overscroll-behavior: contain; }
  .column { box-sizing: border-box; max-width: 47rem; margin: 0 auto; padding: 1.2rem 1.25rem 1.6rem; font-size: 0.97rem; line-height: 1.6; }
  .empty { margin: 22vh 0 0; text-align: center; color: var(--calm-fg-muted); }
  .hello { margin: 12vh auto 0; max-width: 26rem; text-align: center; }
  .hello h3 { margin: 1rem 0 0.4rem; font-size: 1.35rem; font-weight: 650; letter-spacing: -0.01em; }
  .hello p { margin: 0; color: var(--calm-fg-muted); }
  .hello ul { list-style: none; margin: 1.4rem 0 0; padding: 0; display: grid; gap: 0.5rem; }
  .hello li button { width: 100%; min-height: 44px; padding: 0.5rem 1rem; font-size: 0.92rem; border: 1px solid var(--calm-border-strong); border-radius: 22px; background: transparent; }
  .hello li button:hover { background: var(--calm-chip); }
  .day { margin: 1.4rem 0 1rem; text-align: center; font-size: 0.78rem; font-weight: 600; color: var(--calm-fg-muted); }
  .day:first-child { margin-top: 0; }
  .shift { margin: 1rem auto; max-width: 34rem; text-align: center; font-size: 0.82rem; color: var(--calm-fg-muted); }
  article { margin-top: 0.45rem; }
  article.first { margin-top: 1.35rem; }
  article.sought { padding: var(--s2) var(--s3); margin-inline: calc(-1 * var(--s3)); background: var(--sun-wash); box-shadow: inset 4px 0 0 var(--sun); outline: none; }
  :global([dir='rtl']) article.sought { box-shadow: inset -4px 0 0 var(--sun); }
  article.person { display: flex; flex-direction: column; align-items: flex-end; }
  .bubble { max-width: min(85%, 36rem); box-sizing: border-box; padding: 0.6rem 1rem; border-radius: 20px; background: color-mix(in srgb, var(--calm-accent) 17%, var(--calm-surface)); white-space: pre-wrap; overflow-wrap: anywhere; }
  .waits .bubble { opacity: 0.75; }
  time { display: block; margin-top: 0.3rem; font-size: 0.74rem; color: var(--calm-fg-muted); }
  .other .bubble { background: var(--calm-surface-2); box-shadow: inset 0 0 0 1px var(--calm-border-strong); }
  .by { margin: 0 0 0.2rem; font-size: 0.78rem; font-weight: 650; color: var(--calm-fg-muted); }
  .kind { margin: 0 0 0.2rem; font-size: 0.78rem; font-weight: 650; color: var(--calm-warn-text); }
  .kind[data-kind=failure] { color: var(--calm-danger-text); }
  .kind:is([data-kind=finished], [data-kind=look], [data-kind=decision]) { color: var(--calm-fg-muted); }
  .about { display: block; max-width: min(85%, 36rem); margin: 0; padding: 12px 0; padding-inline-start: 0.7rem; border: 0; border-inline-start: 3px solid var(--edge); background: none; font-size: var(--small); text-align: start; color: var(--soft); overflow-wrap: anywhere; }
  .about:hover { color: var(--ink); }
  .at-once { align-self: flex-start; max-width: min(92%, 38rem); margin-top: 0.8rem; padding: var(--s2) var(--s4) var(--s3); border-inline-start: 6px solid var(--sun); background: var(--tint); overflow-wrap: anywhere; }
  .at-once p { margin: 0 0 0.2rem; }
  .at-once .soft { margin: var(--s1) 0 0; font-size: var(--small); color: var(--soft); }
  .leads { min-height: var(--size-tap); padding: 0; border: 0; background: none; font-size: var(--small); font-weight: var(--w-strong); text-decoration: underline; text-underline-offset: 3px; }
  .over { margin: 0.35rem 0 0; font-size: var(--small); color: var(--soft); }
  .undo, article > :global(:is([data-testid=question], [data-testid=look])) { margin-top: 0.6rem; }
  .answers { display: flex; flex-wrap: wrap; align-items: center; gap: 0.3rem 0.5rem; margin: 0 0 0.4rem; padding: 0 0.4rem 0 1.1rem; font-size: var(--small); color: var(--soft); }
  .answers.one { flex-wrap: nowrap; }
  .answers span { min-width: 0; overflow-wrap: anywhere; }
  .answers button { flex: 0 0 auto; display: inline-grid; place-items: center; width: var(--size-tap); height: var(--size-tap); padding: 0; border: 0; border-radius: 50%; background: none; }
  .answers button:hover { background: var(--tint); }
  .answers .which { width: auto; max-width: 100%; padding: 0 0.8rem; font-weight: var(--w-strong); color: var(--ink); border: var(--size-stroke) solid var(--ink); border-radius: 0; }
  .wrong { margin: 0.35rem 0 0; font-size: 0.84rem; color: var(--calm-danger-text); }
  .later { margin: 0.35rem 0 0; font-size: 0.84rem; color: var(--calm-fg-muted); }
  .wrong button + button { margin-left: 0.8rem; }
  .wrong button, .note button { border: 0; padding: 0; background: none; text-decoration: underline; text-underline-offset: 2px; font-weight: 600; }
  .unseen { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }

  .works { display: inline-flex; align-items: center; gap: 0.28rem; margin-top: 1.2rem; padding: 0.35rem 0; border: 0; background: none; font-size: 0.88rem; color: var(--calm-fg-muted); }
  .works:hover { color: var(--calm-fg); }
  .works i { width: 6px; height: 6px; border-radius: 50%; background: currentColor; animation: beat 1.2s infinite ease-in-out; }
  .works i:nth-child(2) { animation-delay: 0.16s; }
  .works i:nth-child(3) { animation-delay: 0.32s; margin-right: 0.35rem; }
  @keyframes beat { 0%, 70%, 100% { opacity: 0.3; } 35% { opacity: 1; } }
  @media (prefers-reduced-motion: reduce) { .works i { animation: none; } }

  .newer { position: absolute; left: 50%; bottom: 6.5rem; transform: translateX(-50%); min-height: 36px; padding: 0 1rem; font-size: 0.85rem; font-weight: 600; border: 1px solid var(--calm-border-strong); border-radius: 18px; background: var(--calm-surface); box-shadow: 0 4px 16px rgba(0, 0, 0, 0.18); }
  footer { flex: 0 0 auto; box-sizing: border-box; width: 100%; max-width: 47rem; margin: 0 auto; padding: 0 1.25rem 1.1rem; }
  .note { margin: 0 0 0.6rem; padding: 0.55rem 0.9rem; font-size: 0.87rem; border-radius: 12px; background: var(--calm-chip); }
  .box { display: flex; align-items: flex-end; gap: 0.3rem; padding: 0.4rem 0.45rem 0.4rem 1.1rem; border: 1px solid var(--calm-border-strong); border-radius: 26px; background: var(--calm-input); }
  .box:focus-within { border-color: var(--calm-accent); box-shadow: 0 0 0 1px var(--calm-accent); }
  textarea { flex: 1; min-width: 0; box-sizing: border-box; max-height: 38vh; padding: 0.55rem 0; border: 0; outline: 0; resize: none; background: transparent; color: var(--calm-fg); font: inherit; font-size: 0.97rem; line-height: 1.45; }
  textarea::placeholder { color: var(--calm-fg-muted); opacity: 1; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .send { flex: 0 0 auto; display: inline-grid; place-items: center; width: 40px; height: 40px; padding: 0; border: 0; border-radius: 50%; color: var(--calm-on-primary); background: var(--calm-primary); }
  .send:disabled { color: var(--calm-fg-muted); background: var(--calm-chip); cursor: default; }
  .reads { margin-top: 0.4rem; border: 0; padding: 0.3rem 0; background: none; font-size: 0.84rem; color: var(--calm-fg-muted); text-decoration: underline; }
  @media (max-width: 719px) {
    header { padding: 0.45rem 0.8rem; }
    .column { padding: 0.9rem 0.95rem 1.2rem; font-size: 1rem; }
    footer { padding: 0 0.6rem 0.6rem; }
    textarea { font-size: 16px; }
    .send { width: 44px; height: 44px; }
    .look { min-height: 40px; }
  }
</style>
