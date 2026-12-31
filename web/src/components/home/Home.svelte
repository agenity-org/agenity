<!--
  Home: the first page (docs/adr/0031). How a project stands, in one sentence; what waits for the person,
  before everything else; who is at work; and what is new since they were here last. With several projects
  there is one such page above them. It gets all that it shows, and asks nobody.

  A moment that is over (home.past) shows what was asked and in work then. Nothing can be pressed there but
  what leads somewhere.

  Props:
    home              what GET /api/v1/home has said, null while there is nothing yet
    of, since         its address, and when that came
    waits             what it said last is of another moment than the page shows: only the name of the project counts
    trouble           why there is nothing new, "" when there is
    hero(name)        a snippet in place of the sentence at the top, as wide as the page: how far this project is, with
                      its burn-down
    fell(name)        a snippet with one line, when a score of this project fell
    state(name)       a snippet with the way to all of the state, where the page has no name for it in sight
    corner            a snippet at the end of the first line: where a phone goes on to all else
    onproject(name)   another project, null for all of them
    onwork(name)      to see what an agent does
    onchat(name)      to talk with an agent, "" for Agenity itself
    sheetOf(ticket, team, agent)  what a link to the sheet of this ticket needs, null where there is none; without it the link leads to the Git server
    onsent()          an answer has gone out, or they want to try again
-->
<script>
  import { go, plain, stays, to } from '../../lib/here.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { cardsOf, inOneLine, takeBack, whenWas } from '../../lib/home.svelte.js';
  import AsOf from '../../parts/AsOf.svelte';
  import Badge from '../../parts/Badge.svelte';
  import Bar from '../../parts/Bar.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { choose, projectName } from '../../lib/project.svelte.js';
  import { say, w } from '../../words/index.js';
  import { long } from '../../words/state.js';
  import Face from '../chat/Face.svelte';
  import Rests from '../state/Rests.svelte';
  import SignInsThere from '../ws/SignInsThere.svelte';
  import Small from '../state/Small.svelte';
  import Kept from './Kept.svelte';
  import Look from './Look.svelte';
  import Proofs from './Proofs.svelte';
  import Question from './Question.svelte';

  let { home = null, of = '', since = 0, waits = false, trouble = '', hero = null, fell = null, state: charts = null, corner = null, onproject = () => {}, onwork = () => {}, onchat = () => {}, onsent = () => {}, sheetOf = () => null } = $props();

  const t = w.home;
  const ALL = '/'; // no project has this name
  let top = $state();
  const past = $derived(!!home?.past);
  // Who cannot go on. Those who wait for a sign-in in the cluster stand with the button for that.
  const resting = $derived(past ? [] : home?.rest ?? []), among = (who) => resting.some((r) => r.who === who);
  const needsSignIn = $derived(live.asksThere.map((a) => ({ ...a, waits: a.waits.filter(among) })).filter((a) => a.waits.length));
  const rests = $derived(resting.filter((r) => !needsSignIn.some((a) => a.waits.includes(r.who))));
  const headed = $derived(!!hero && !!home && !home.all); // somebody else says how it stands
  // Only the name goes there: a new answer with the same name is nothing new for a chart with 50,000 moments.
  const name = $derived(home?.name ?? '');
  const now = $derived(past ? Date.parse(home.now) : undefined);
  const when = (at) => whenWas(at, now);

  const leads = $derived(new Set([home?.lead, ...(home?.projects || []).map((p) => p.lead), ...(home?.rest || []).map((r) => r.lead && r.who)].filter(Boolean)));
  /** Who it is, for a person. On the page above all the project stands there too. */
  function whoIs(name, team) {
    const is = t.agent(name, leads.has(name));
    return home?.all && team ? t.of(is, projectName(team)) : is;
  }
  const faceOf = (one) => ({ name: one.name, team: one.team, lead: one.lead });
  const numberOf = (ticket) => (ticket ? t.ticket(ticket.number) : '');
  const linkOf = (ticket, team, agent) => (ticket?.number && sheetOf(ticket, team, agent)) || (ticket?.url ? { href: ticket.url, target: '_blank', rel: 'noopener noreferrer' } : null);
  const inLine = (...parts) => parts.filter(Boolean).join(' · ');

  let back = $state({}); // the decision that was taken back → what came of it
  async function undo(id) {
    if (back[id]) return;
    back = { ...back, [id]: { goes: true } };
    const no = await takeBack(id);
    back = { ...back, [id]: { says: no || t.tookBack } };
  }
  const older = $derived((home?.decided || []).filter((d) => !home.news.some((n) => n.id === d.id)));

  // What they have just kept stays here until they go, so that they can read where it lies.
  let kept = $state([]);
  const look = $derived([...(home?.look || []), ...(past ? [] : kept.filter((k) => !home?.look.some((l) => l.id === k.id) && (home?.all || k.team === home?.name)))].sort((a, b) => (a.at < b.at ? -1 : 1)));

  const waited = $derived.by(() => {
    const days = home?.waited || [], asked = days.reduce((n, d) => n + d.asked, 0), hours = days.reduce((n, d) => n + d.hours, 0);
    return !asked && hours < 0.1 ? '' : t.waited(days.length, asked, hours);
  });
  const calm = $derived(!home?.questions.length && !look.length && !home?.kept); // nothing waits: what is new stands under the sentence that says so
  // What went wrong is not one of forty lines of news: it comes right after what waits for the person, in short, and beside the name of the project
  // stands that there is something. Where there is room it stands beside the questions.
  const SOME = 3;
  const wrong = $derived((home?.news || []).filter((n) => n.kind === 'problem')), fresh = $derived((home?.news || []).filter((n) => n.kind !== 'problem'));
  let width = $state(0), wentTo = $state();
  const aside = $derived(width >= 1060 && !calm);
  const isNew = $derived(past ? t.newThen : home?.first ? t.newFirst : t.newSince(whenWas(home?.since, now, true)));
  const read = $derived(home?.now ? whenWas(home.now) : ''); // when it was so, on the clock of now
</script>

{#snippet undoes(id)}
  {#if back[id]?.says}<p class="soft" role="status">{back[id].says}</p>
  {:else}<Button busy={!!back[id]} onclick={() => undo(id)}>{back[id] ? t.takesBack : t.takeBack}</Button>{/if}
{/snippet}

{#snippet wentWrong()}
  {#if wrong.length}
    <section class="wrong" aria-labelledby="home-wrong">
      <h2 id="home-wrong" tabindex="-1" bind:this={wentTo}>{t.wrong} <span class="n">{wrong.length}</span></h2>
      <Rows>{#each wrong.slice(0, SOME) as n (n.id)}{@render went(n)}{/each}</Rows>
      {#if wrong.length > SOME}<details><summary>{t.moreWrong(wrong.length - SOME)}</summary><Rows>{#each wrong.slice(SOME) as n (n.id)}{@render went(n)}{/each}</Rows></details>{/if}
    </section>
  {/if}
{/snippet}

{#snippet went(n)}
  <Row title={inOneLine(n.text)} more={inLine(n.by ? whoIs(n.by, n.team) : home.all && n.team && projectName(n.team), when(n.at), numberOf(n.ticket))} data-testid="home-wrong"
    {...(n.by ? { onclick: () => onchat(n.by) } : linkOf(n.ticket, n.team))} />
{/snippet}

<div class="home" bind:this={top} bind:clientWidth={width} {@attach stays('home')} data-testid="home">
  <header data-on="sun">
    <div class="in" class:headed class:cornered={!!corner}>
      {@render corner?.()}
      <div class="first">
      {#if home?.names?.length > 1}
        <h1 class="heard">{home.all ? t.all : projectName(home.name)}</h1>
        <select data-leads aria-label={t.project} value={home.all ? ALL : home.name} onchange={(e) => onproject(e.currentTarget.value === ALL ? null : e.currentTarget.value)}>
          <option value={ALL}>{t.all}</option>
          {#each home.names as name (name)}<option value={name}>{projectName(name)}</option>{/each}
        </select>
      {:else}<h1>{!home || (home.all && !home.projects.length) ? t.title : home.all ? t.all : projectName(home.name)}</h1>{/if}
      <!-- Beside the name it is in sight on every screen, covers nothing, and the picture below does not move when it comes. -->
      {#if wrong.length && !aside && !waits}<Button quiet onclick={() => { wentTo?.scrollIntoView({ block: 'start' }); wentTo?.focus({ preventScroll: true }); }} data-leads data-testid="home-went-wrong">{t.wentWrong(wrong.length)}</Button>{/if}
      </div>
      {#if home && !headed}
        <div class:waits inert={waits}>
          {#if past}<p>{t.wasSo(whenWas(home.now))}</p>{/if}
          {#if !home.all || home.projects.length}<p class="says" data-testid="home-says">{home.says}</p>{/if}
          {#if home.of > 0 && !home.all}<div class="far"><Bar label={home.unit === 'tickets' ? t.tickets : t.points} part={home.proven / home.of} says={t.pointsOf(say(home.proven), say(home.of))} more={home.guessed ? t.guessed(home.guessed) : ''} /></div>{/if}
          {#if home.tickets === 'old'}<p data-testid="home-old">{home.tickets_read ? t.oldTickets(when(home.tickets_read)) : t.noServer}</p>{/if}
        </div>
      {/if}
    </div>
  </header>
  {#if headed}{@render hero(name)}{/if}

  <div class="in">
    {#if home}
      <AsOf {of} at={since} />
      {#if trouble}<div data-leads><Trouble title={waits ? t.notShown : t.notNew(read)} why={trouble} onagain={onsent} /></div>
      {:else if waits}<div class="comes"><Waiting what={t.the} rows={0} /></div>{/if}
      {#if home.all && !home.projects.length && !waits}
        <Empty title={t.none}>{t.noneWhy}{#snippet action()}<Button full onclick={() => onchat('')} data-leads>{t.begin}</Button>{/snippet}</Empty>
      {/if}

      {#if fell && !home.all && (waits || !past)}<div class:waits inert={waits}>{@render fell(name)}</div>{/if}
      <!-- It keeps its place, so that the picture above stays where the hand is. -->
      <div class="columns" class:calm class:waits inert={waits}>
        {#if !home.news.length}<p class="same soft">{past ? t.sameThen : home.first ? t.sameFirst : t.same(whenWas(home.since, now, true))}</p>{/if}
        <div class="left">
          <section class="you" aria-labelledby="home-you">
            <h2 id="home-you">{past ? t.forYouThen : t.forYou} {#if !past}<Badge count={home.for_you} />{:else if home.for_you}<span class="n">{home.for_you}</span>{/if}</h2>
            {#if home.questions.length}
              <p class="soft">{t.only}</p>
              {#each cardsOf(home.questions) as [card, qs] (card)}{@const q = qs[0]}
                {#if q.proof}<Proofs all={qs} who={whoIs(q.from, q.team)} when={when(q.at)} {past} {onsent} />
                {:else}<Question {q} who={whoIs(q.from, q.team)} when={when(q.at)} {past} {onsent} />{/if}
              {/each}
            {:else if past || t.quiet(home)}<p class="soft">{past ? t.nothingThen : t.quiet(home)}</p>{/if}
            {#if needsSignIn.length}<SignInsThere home asks={needsSignIn} onchanged={onsent} />{/if}
            {#if rests.length}<div class="rest"><Rests {rests} called={whoIs} /></div>{/if}
            {#if waited}<p class="soft" data-testid="home-waited">{waited}</p>{/if}
          </section>
          {#if !aside}{@render wentWrong()}{/if}
          {#if home.waits && !past}
            <section class="others" aria-labelledby="home-waits">
              <h2 id="home-waits">{w.waits.title}</h2>
              <Rows><Row title={w.waits.home(home.waits)} more={home.waits.since ? w.waits.longest(long(Math.max(0, Date.parse(home.now) - Date.parse(home.waits.since))), projectName(home.waits.for)) : ''} href={to('waits')} onclick={(e) => { if (plain(e)) { e.preventDefault(); choose(home.all ? '' : home.name, { replace: true }); go(to('waits')); } }} data-testid="home-waits" /></Rows>
            </section>
          {/if}

          {#if look.length || home.kept}
            <section class="look" aria-labelledby="home-look">
              <h2 id="home-look">{t.look} {#if home.look.length}<span class="n">{home.look.length}</span>{/if}</h2>
              {#each look as l, i (l.id)}
                <Look {l} who={whoIs(l.from, l.team)} when={when(l.at)} {past} shows={i < 3} onwho={() => onchat(l.from)} onkept={(k) => { kept = [...kept.filter((o) => o.id !== k.id), k]; onsent(); }} />
              {:else}<p class="soft">{t.nothingNew}</p>{/each}
              {#if home.kept && !past}<Kept count={home.kept} {onsent} />{/if}
            </section>
          {/if}

          {#if home.all && home.projects.length}
            <section class="projects" aria-labelledby="home-projects">
              <h2 id="home-projects">{t.projects}</h2>
              <Rows>
                {#each home.projects as p (p.name)}
                  <Row title={projectName(p.name)} more={p.says} onclick={() => { onproject(p.name); top?.scrollTo(0, 0); }} data-testid="home-project">
                    {#snippet lead()}<Face chat={{ name: projectName(p.name), team: p.name, lead: projectName(p.name) === p.name }} size={44} />{/snippet}
                    {#snippet tail()}{#if p.left}<Small left={p.left} />{/if}<Badge count={past ? 0 : p.for_you} />{/snippet}
                  </Row>
                {/each}
              </Rows>
            </section>
          {/if}
        </div>

        <div class="right">
          {#if aside}{@render wentWrong()}{/if}
          {#if charts && !home.all}<div class="charts">{@render charts(name)}</div>{/if}
          <section class="work" aria-labelledby="home-work">
            <h2 id="home-work">{past ? t.workThen : t.work} {#if home.work.length}<span class="n">{home.work.length}</span>{/if}</h2>
            <Rows>
              {#each home.work as one (one.name)}
                <Row title={whoIs(one.name, one.team)} more={one.model} onclick={() => onwork(one.name)} data-testid="home-works">
                  {#snippet lead()}<Face chat={faceOf(one)} size={44} />{/snippet}
                  <div class="does" data-testid="home-does">
                    {#if one.ticket}{@const link = linkOf(one.ticket, one.team, one.name)}<p>{#if link}<a {...link}>{numberOf(one.ticket)} {one.ticket.title}</a>{:else}{numberOf(one.ticket)} {one.ticket.title}{/if}</p>{/if}
                    {#if past && one.since}<p class="soft">{t.since(when(one.since))}</p>
                    {:else if one.step}<p class="soft">{inLine(inOneLine(one.step, 160), when(one.at))}</p>{/if}
                  </div>
                </Row>
              {:else}<li class="soft">{past ? t.nothingThen : t.nobody}</li>{/each}
            </Rows>
          </section>
          {#if fresh.length || older.length}<section class="news" data-testid="home-is-new" aria-label={fresh.length ? isNew : t.decided(older.length)}>
            {#if fresh.length}
            <h2>{isNew}</h2>
            <Rows>
              {#each fresh as n (n.id)}
                <Row title={t.itWas(t.what[n.kind] ?? n.kind, inOneLine(n.text))} more={inLine(n.said, n.by ? whoIs(n.by, n.team) : home.all && n.team && projectName(n.team), when(n.at), numberOf(n.ticket))} data-testid="home-news"
                  {...(n.by ? { onclick: () => onchat(n.by) } : linkOf(n.ticket, n.team))}>
                  {#if n.kind === 'decision' && !past}{@render undoes(n.id)}{/if}
                </Row>
              {/each}
            </Rows>
            {/if}
            {#if home.more_news}<p class="soft">{t.more(home.more_news)}</p>{/if}
            {#if older.length}
              <details>
                <summary>{t.decided(older.length)}</summary>
                <Rows>
                  {#each older as d (d.id)}
                    <Row title={inOneLine(d.text)} more={inLine(whoIs(d.from, d.team), when(d.at))} onclick={() => onchat(d.from)}>{@render undoes(d.id)}</Row>
                  {/each}
                </Rows>
              </details>
            {/if}
          </section>{/if}
        </div>
      </div>
    {:else if trouble}<div data-leads><Trouble title={t.notShown} why={trouble} onagain={onsent} /></div>
    {:else}<Waiting what={t.the} rows={5} />{/if}
  </div>
</div>

<style>
  .home { height: 100%; min-height: 0; overflow-y: auto; container-type: inline-size; background: var(--ground); color: var(--ink); }
  .in { max-width: 74rem; margin: 0 auto; padding: var(--s4) var(--size-side) var(--s5); }
  .in > :global(.trouble), .in > :global(.empty) { margin-bottom: var(--s5); }
  h1 { font-size: var(--name); min-height: var(--size-tap); line-height: var(--size-tap); overflow-wrap: anywhere; }
  select { max-width: 100%; min-height: var(--size-tap); margin-inline-start: -4px; border: 0; background: var(--ground); font-size: var(--name); font-weight: var(--w-head); text-overflow: ellipsis; cursor: pointer; field-sizing: content; }
  .says { max-width: 46rem; font-size: clamp(var(--title), 3.4cqi, 2rem); font-weight: var(--w-head); line-height: 1.15; text-wrap: balance; overflow-wrap: anywhere; }
  .far { max-width: 46rem; margin-top: var(--s2); }
  header p + p { margin-top: var(--s1); }
  header .in { padding-block: var(--s2) var(--s4); }
  header .headed { padding-bottom: 0; }
  header .cornered { position: relative; }
  .first { display: flex; align-items: center; gap: var(--s4); }
  .cornered .first { margin-inline-end: var(--size-tap); }
  .first :is(h1, select) { min-width: 0; }
  .first > :global(.button) { flex: none; font-size: var(--small); }
  h2 { display: flex; align-items: center; gap: var(--s2); margin-bottom: var(--s2); }
  .n { font-size: var(--name); font-weight: var(--w-text); color: var(--soft); }
  .soft { font-size: var(--small); color: var(--soft); }
  .you > .soft { max-width: 36rem; }
  .you > :global([data-testid='question']) { margin-top: var(--s3); }
  .you > :global([data-testid='question'] + .soft) { margin-top: var(--s3); }
  .you > .rest:not(h2 + .rest) { margin-top: var(--s2); }
  .you > .rest + .soft { margin-top: var(--s3); }
  .columns { display: flex; flex-direction: column; gap: var(--s6); }
  .waits { visibility: hidden; }
  .comes { position: absolute; }
  .left, .right { display: contents; }
  /* On a phone the state stands above who is at work. */
  .you, .wrong, .others { order: 1; } .look { order: 2; } .charts, .projects { order: 3; } .work { order: 4; } .news, .same { order: 5; }
  section { min-width: 0; }
  #home-wrong { scroll-margin-top: var(--s4); }
  .does { margin-top: -8px; margin-inline-start: calc(44px + var(--s3)); overflow-wrap: anywhere; }
  .does a { display: inline-block; padding-block: 11px; margin-block: -11px; color: inherit; text-underline-offset: 3px; }
  summary { min-height: var(--size-tap); line-height: var(--size-tap); font-size: var(--small); font-weight: var(--w-strong); color: var(--soft); cursor: pointer; }
  details { margin-top: var(--s2); }
  @container (min-width: 700px) {
    .in { padding-inline: var(--size-sideWide); }
    .columns { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 0 var(--s6); align-items: start; }
    .same { grid-column: 1 / -1; order: 0; margin-bottom: var(--s4); }
    .left, .right { display: flex; flex-direction: column; gap: var(--s6); min-width: 0; }
    /* What waits needs the room for a question with its answers and for a picture with what one does about it: it has the
       whole width, and all else stands beside each other under it. */
    .columns:not(.calm) > div { grid-column: 1 / -1; }
    .columns:not(.calm) > .right { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); align-items: start; margin-top: var(--s6); }
    .columns:not(.calm) .charts, .work:last-child { grid-column: 1 / -1; }
    /* Nothing waits: that is one sentence, so what is new stands under it, and who is at work beside both. */
    .calm { grid-template-rows: auto auto auto auto auto 1fr; }
    .calm > div { display: contents; }
    .calm .you { grid-area: 2 / 1; }
    .calm .wrong { grid-area: 3 / 1; margin-top: var(--s6); }
    .calm .others { grid-area: 4 / 1; margin-top: var(--s6); }
    .calm :is(.charts, .projects) { grid-area: 5 / 1; margin-top: var(--s6); }
    .calm .news { grid-area: 6 / 1; margin-top: var(--s6); }
    .calm .work { grid-area: 2 / 2 / span 5; }
  }
  @container (min-width: 1060px) {
    .columns { grid-template-columns: minmax(0, 6fr) minmax(0, 5fr); }
    .columns:not(.calm) > .left { grid-column: 1; }
    .columns:not(.calm) > .right { grid-column: 2; display: flex; margin-top: 0; }
  }
</style>
