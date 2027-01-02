<!--
  Library: what a project knows, and where it stands (docs/adr/0036). One asks in words and gets the places in the texts,
  tickets and commits that speak of it, never a sentence without its source. How things belong together and from where all
  this comes are parts of their own; an answer has the map of what it found under it.

  A frame places it; it takes the width that it gets. What it shows is in three words, for an address of the page:
    team       the project
    part       files, relations or sources
    question   what was asked, to bind
    center     the thing in the middle of the map, to bind: its address
    opened     the source that lies open, to bind: its address, with the place in it
-->
<script>
  import { untrack } from 'svelte';
  import Belongs from './Belongs.svelte';
  import Scans from './Scans.svelte';
  import Elsewhere from './Elsewhere.svelte';
  import Files from './Files.svelte';
  import Stores from './Stores.svelte';
  import Source from './Source.svelte';
  import AsOf from '../../parts/AsOf.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import SayBox from '../../parts/SayBox.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { about, bySource, called, countsOf, helps, pieces, thing, unreadOf, when } from '../../lib/library.js';
  import { goToMessage } from '../../lib/chats.svelte.js';
  import { cameAt, known } from '../../lib/kept.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { size } from '../../lib/size.svelte.js';
  import { still } from '../../lib/still.js';
  import { lang, say, w } from '../../words/index.js';

  let { team, part = 'files', question = $bindable(''), center = $bindable(''), opened = $bindable('') } = $props();
  const t = w.library, FEW = 6, MANY = 20;

  // What there is. Again every minute and when somebody comes back to the page, and every few seconds while something is still to come: the Git server starts, a
  // source is read for the first time, or it could not be read, or scans are.
  let has = $state(null), trouble = $state(''), now = $state(Date.now());
  async function read() {
    const of = team;
    try { const answer = await ask(about(of)); if (of === team) { has = answer; trouble = ''; now = Date.now(); } }
    catch (e) { if (of === team) trouble = e.message; }
  }
  const something = $derived(!!has?.sources.some((s) => s.read || s.said)); // there is something to show
  const early = $derived(!!has?.starts || !!has?.repo && !['repository', 'tickets'].every((of) => has.sources.some((s) => s.source === of && (s.read || s.said))));
  const fails = $derived(!!has && !early && has.sources.some((s) => s.said));
  $effect(() => {
    team;
    has = known(about(team))?.value ?? null; trouble = '';
    read();
  });
  $effect(() => onBack(read));
  $effect(() => { const again = setInterval(() => { if (!document.hidden) read(); }, early || has?.scans?.fetches ? 2000 : fails || trouble || has?.scans?.waiting ? 10_000 : 60_000); return () => clearInterval(again); });
  $effect(() => { const back = () => { if (!document.hidden) read(); }; document.addEventListener('visibilitychange', back); return () => document.removeEventListener('visibilitychange', back); });
  async function takes(part) {
    const of = team, answer = await ask(about(of, part), 'POST');
    if (of === team) await still(root, SEEN, () => { has = answer; trouble = ''; now = Date.now(); });
  }
  const tries = () => { const of = team; return takes('read').catch((e) => { if (of === team) trouble = e.message; }); };

  // The answer to the question. A slow one that comes after the next question is not shown any more.
  let answer = $state(null), refused = $state(''), most = $state(FEW), near = $state(false), turn = 0;
  let quiet = $state(false), other = $state(false); // it was asked again by itself, and the answer is another one since
  async function find(words, limit) {
    const mine = ++turn;
    refused = ''; quiet = other = false;
    try { const found = await ask(about(team, 'search', { q: words, limit })); if (mine === turn) { answer = found; now = Date.now(); } }
    catch (e) { if (mine === turn) refused = e.message; }
  }
  $effect(() => {
    team;
    const words = question.trim();
    turn++; answer = null; refused = ''; near = false; most = FEW; quiet = other = false;
    if (words) find(words, FEW);
  });
  // An answer belongs to what had been read when it was given. When a source was read again, the open question is asked
  // again. One that changes nothing is not noticed, and one that fails leaves the answer that is there.
  const says = (a) => JSON.stringify([a.results.map((h) => [h.id, h.state, h.text]), a.unknown, a.near?.map((h) => h.id), a.meant?.map((h) => h.id)]);
  const stands = $derived(has ? JSON.stringify([early, has.sources.map((s) => [s.source, s.read, s.said]), has.scans?.waiting]) : '');
  let given = '';
  $effect(() => {
    if (stands && given && stands !== given) untrack(findAgain);
    given = stands;
  });
  async function findAgain() {
    const words = question.trim(), waited = soon;
    if (!words) return;
    if (!answer) return find(words, most);
    const mine = ++turn, found = await ask(about(team, 'search', { q: words, limit: most })).catch(() => null);
    if (!found || mine !== turn) return;
    const isOther = !waited && says(found) !== says(answer);
    quiet = !waited; // the one that somebody waits for is read out, else only that there is another one
    await still(root, SEEN, () => { answer = found; refused = ''; now = Date.now(); other ||= isOther; });
  }
  let text = $state('');
  // What was not looked through.
  const missing = $derived((answer?.not_asked || []).filter((s) => !helps(s)));
  const found = $derived(bySource(answer?.results || []));
  const soon = $derived(early && !!question.trim() && !refused && !!answer && !found.length); // nothing yet, and not all was read
  // The map shows where the person went; else what answers the question, and without one what most others speak of.
  const middle = $derived(center || (question.trim() ? thing(found[0]?.[0].id || '') : has?.center) || '');
  function asks(words) { center = ''; question = words.trim(); }

  // To the message in which something was shown. First the source closes: what lies over the page keeps the keyboard, and gives it back when it goes.
  let wanted = null;
  $effect(() => { if (!opened && wanted) { const { chat, id } = wanted; wanted = null; goToMessage(chat, id); } });

  const SEEN = 'h2, h3, li, section'; // what one can have before the eyes, see still.js
  let trying = $state(false), root = $state();
  let map = $state();
  function shows(id) { opened = ''; center = id; requestAnimationFrame(() => map?.scrollIntoView({ block: 'start', behavior: 'smooth' })); }
  const counts = (s) => countsOf(s.count).map((k) => t.counted(k, s.count[k], say(s.count[k]))).join(', ') || t.empty;
  /** A source in one line: what is wrong with it stands first. */
  const lineOf = (s) => [s.said, counts(s), s.read ? t.read(when(s.read, now, lang)) : !s.said && t.notRead].filter(Boolean).map((part) => part.replace(/\.$/, '')).join('. ') + '.';
  let wide = $state(''); // the source that says all of it
</script>

{#snippet tryAgain()}<Button busy={trying} onclick={async () => { trying = true; try { await tries(); } finally { trying = false; } }}>{trying ? w.parts.trying : w.parts.tryAgain}</Button>{/snippet}
{#snippet again()}{@render tryAgain()}{#if trouble}<p class="silent" role="alert">{trouble}</p>{/if}{/snippet}
{#snippet comesNear()}<Button onclick={() => (near = true)}>{t.near}</Button>{/snippet}

{#snippet hits(groups, label)}
  <ol aria-label={label}>
    {#each groups as group, i (group[0].id)}
      {@const h = group[0]}
      <li>
        <span class="number" aria-hidden="true">{i + 1}</span>
        <div class="hit">
          <button class="name" onclick={() => (opened = h.id)}><b>{called(h)}</b><small>{[t.kind(h.kind), when(h.when, now, lang)].filter(Boolean).join(', ')}</small></button>
          {#if h.state === 'replaced'}<p class="state">{#if h.by?.there}{t.replacedBy} <button class="to" onclick={() => (opened = h.by.id)}>{called(h.by)}</button>{:else}{t.replaced}{/if}</p>
          {:else if h.state === 'source-changed'}<p class="state">{t.moved}</p>{/if}
          {#each group as one (one.id)}
            {#if one.state === 'amended'}<p class="state">{t.clauseChangedBy} <button class="to" onclick={() => (opened = one.by.id)}>{called(one.by)}</button></p>{/if}
            <button class="text" onclick={() => (opened = one.id)}>{#if one.head && !one.text.startsWith(one.head)}<small>{one.head}</small>{/if}<span>{#each pieces(one) as p}{#if p.hit}<mark>{p.text}</mark>{:else}{p.text}{/if}{/each}</span></button>
          {/each}
          {#if h.why}<p class="why"><small>{t.why}</small> <q>{h.why}</q></p>{/if}
        </div>
      </li>
    {/each}
  </ol>
{/snippet}

<div class="library" class:lists={part === 'sources'} data-testid="library" tabindex="-1" bind:this={root}>
  {#if has && !has.repo && !has.starts}
    <Empty title={t.noRepository}>{t.noRepositoryWhy}</Empty>
  {:else if !has && trouble}
    <Trouble title={t.failedAll} why={trouble} onagain={read} />
  {:else}
    {#if has}<AsOf of={about(team)} at={cameAt(about(team))} />{/if}
    {#if part === 'files'}<SayBox bind:value={text} label={t.ask} placeholder={t.placeholder} onsend={asks} testid="library" />{/if}

    {#if question.trim()}
      <section class="answer" aria-live={quiet ? 'off' : 'polite'} data-testid="library-answer">
        <h2><q>{question.trim()}</q></h2>
        {#if refused}<Trouble title={t.failed} why={refused} onagain={() => find(question.trim(), most)} />
        {:else if !answer}<Waiting what={t.looking} />
        {:else}
          {#if !soon && answer.read}<p class="silent" aria-live="off">{t.asOf(when(answer.read, now, lang))} <b role="status">{other ? t.other : ''}</b></p>{/if}
          {#if found.length}
            {@render hits(found, t.answer)}
            {#if found.length >= most && most < MANY}<Button onclick={() => find(question.trim(), (most = MANY))}>{t.more}</Button>{/if}
          {:else if soon}<Empty title={t.soon}>{has.starts ? t.soonStarts : t.soonReads}</Empty>
          {:else}
            <Empty title={missing.length ? t.nothingInRest : t.nothing} action={answer.near?.length && !near ? comesNear : undefined}>{missing.length ? t.nothingInRestWhy : answer.unknown?.length ? t.unknown(answer.unknown) : t.nothingWhy}</Empty>
            {#if near}<h3>{t.nearIs}</h3>{@render hits(bySource(answer.near), t.nearIs)}{/if}
          {/if}
          {#if answer.meant?.length}
            <h3>{t.meant}</h3>
            <p class="how">{t.meantHow}</p>
            {@render hits(bySource(answer.meant), t.meant)}
          {/if}
          {#each (answer.not_asked || []).filter(helps) as s (s.source)}<p class="silent">{s.why}</p>{/each}
          {#if !early && missing.length}
            {#each missing as s (s.source)}<p class="silent">{t.notAsked(s.source, s.why)}</p>{/each}
            {@render again()}
          {/if}
        {/if}
      </section>
    {/if}

    {#if !has}<Waiting what={t.looking} />
    {:else if soon}<!-- the answer says it -->
    {:else if has.starts}<section><Empty title={t.starts}>{something ? t.startsBefore : t.startsWhy}</Empty></section>
    {:else if !something}<section><Empty title={t.first}>{t.firstWhy}</Empty></section>
    {/if}
    {#if something}
      {#if part === 'relations' && !middle}<section><Empty title={w.artifacts.relationsNone}>{w.artifacts.relationsNoneWhy}</Empty></section>{/if}
      {#if middle && (part === 'relations' || question.trim())}
        <section bind:this={map} class="map">
          <h2>{t.together}</h2>
          <p class="how">{t.togetherHow}</p>
          <Belongs {team} id={middle} ongo={(id) => (center = id)} onopen={(id) => (opened = id)} />
        </section>
      {/if}
      {#if part === 'files' && !question.trim()}
        {#if fails}<section>{#each has.sources.filter((s) => s.said && !helps(s)) as s (s.source)}<p class="silent">{t.notAsked(s.source, s.said)}</p>{/each}{@render again()}</section>{/if}
        <Files {team} {stands} onopen={(id) => (opened = id)} />
      {/if}
    {/if}
    {#if part === 'sources' && something}
      <section data-testid="library-sources">
        <header><h2>{t.sources}</h2>{#if fails}{@render tryAgain()}{/if}</header>
        {#if fails && trouble}<p class="silent" role="alert">{trouble}</p>{/if}
        <Rows label={t.sources}>
          {#each has.sources as s (s.source)}
            {@const no = unreadOf(s.count)}{@const left = no.reduce((n, kind) => n + s.count[kind], 0)}{@const shows = wide === s.source}{@const opens = left > 0 || !!s.said || size.tight}
            {#snippet unread()}<small class="silent">{t.unread([['', left, say(left)]])}</small>{/snippet}
            <Row title={t.from[s.source] || s.source} more={lineOf(s)} clip={!shows} onclick={opens ? () => (wide = shows ? '' : s.source) : undefined} aria-expanded={opens ? shows : undefined} tail={left ? unread : undefined}>
              {#if shows && left}<p class="silent">{t.unread(no.map((kind) => [kind, s.count[kind], say(s.count[kind])]))}</p>{/if}
            </Row>
          {/each}
          {#if has.scans?.waiting}<Scans scans={has.scans} onfetch={() => takes('scans')} />{/if}
        </Rows>
      </section>
    {/if}
    {#if part === 'sources' && has && !has.starts}<Elsewhere {team} onnews={read} />{/if}
    {#if part === 'sources' && something && !has.starts}<Stores {team} />{/if}
  {/if}
</div>

{#if opened}<Source {team} id={opened} repo={has?.repo} onclose={() => (opened = '')} ongo={(id) => (opened = id)} onbelongs={shows} onmessage={(chat, id) => { wanted = { chat, id }; opened = ''; }} />{/if}

<style>
  .library { width: 100%; max-width: 45rem; color: var(--ink); }
  .lists { max-width: none; }
  .library:focus { outline: 0; } /* it only holds the place of the keyboard */
  section { margin-top: var(--s5); }
  section:first-child { margin-top: 0; }
  header { display: flex; align-items: center; justify-content: space-between; gap: var(--s3); }
  .answer h2 { overflow-wrap: anywhere; }
  .answer h3 { margin-top: var(--s4); }
  .answer > :global(* + *) { margin-top: var(--s3); }
  ol { list-style: none; }
  li { display: grid; grid-template-columns: 28px minmax(0, 1fr); padding: var(--s1) 0 var(--s2); border-top: 1px solid var(--line); }
  .number { padding-top: 11px; font-weight: var(--w-strong); }
  .hit { min-width: 0; overflow-wrap: anywhere; }
  .hit button { display: block; width: 100%; border: 0; background: none; text-align: start; cursor: pointer; }
  .name { min-height: var(--size-tap); padding: 10px 0 var(--s1); }
  .name small, .text small { display: block; font-size: var(--small); color: var(--soft); }
  .text { padding: var(--s1) 0; color: var(--ink); }
  .text small, .text span, .why q { unicode-bidi: plaintext; } /* an Arabic clause begins at the right, also on an English page */
  .text span { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 6; line-clamp: 6; overflow: hidden; white-space: pre-line; }
  @media (hover: hover) { .name:hover b, .to:hover { text-decoration: underline; text-underline-offset: 3px; } .text:hover { background: var(--tint); box-shadow: 0 0 0 var(--s1) var(--tint); } }
  mark { background: var(--sun-wash); color: inherit; font-weight: var(--w-strong); }
  .state { margin: var(--s1) 0; font-weight: var(--w-strong); }
  .state .to { display: inline; width: auto; min-height: 0; padding: var(--s1) 0; font-weight: inherit; text-decoration: underline; text-underline-offset: 3px; }
  .why { margin-top: var(--s1); font-size: var(--small); color: var(--soft); }
  .why small { font-size: inherit; }
  .how, .silent { color: var(--soft); font-size: var(--small); }
  .how { margin: var(--s1) 0 var(--s3); }
  .map { scroll-margin-top: var(--s3); }
</style>
