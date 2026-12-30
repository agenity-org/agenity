<!--
  Home: the first page (docs/adr/0031). How a project stands, in one sentence; what waits for the person,
  before everything else; who is at work; and what is new since they were here last. With several projects
  there is one such page above them. It gets all that it shows, and asks nobody.

  A moment that is over (home.past) shows what was asked and in work then. Nothing can be pressed there but
  what leads somewhere.

  Props:
    home              what GET /api/v1/home has said, null while there is nothing yet
    trouble           why there is nothing new, "" when there is
    hero(home)        a snippet in place of the sentence at the top: with the burn-down of the project
    state(home)       a snippet with the state of the project in six questions
    onproject(name)   another project, null for all of them
    onwork(name)      to see what an agent does
    onchat(name)      to talk with an agent, "" for Agenity itself
    onsent()          an answer has gone out
-->
<script>
  import { inOneLine, takeBack, whenWas } from '../../lib/home.svelte.js';
  import Face from '../chat/Face.svelte';
  import Kept from './Kept.svelte';
  import Look from './Look.svelte';
  import Question from './Question.svelte';

  let { home = null, trouble = '', hero = null, state: charts = null, onproject = () => {}, onwork = () => {}, onchat = () => {}, onsent = () => {} } = $props();

  const ALL = '/'; // no project has this name
  let top = $state();
  const past = $derived(!!home?.past);
  const now = $derived(past ? Date.parse(home.now) : undefined);
  const when = (at) => whenWas(at, now);

  const leads = $derived(new Set([home?.lead, ...(home?.projects || []).map((p) => p.lead)].filter(Boolean)));
  /** Who it is, for a person: the lead by what it is. On the page above all the project stands there too. */
  function whoIs(name, team) {
    const is = leads.has(name) ? 'Tech Lead' : name;
    return home?.all && team ? `${is} · ${team}` : is;
  }
  const faceOf = (w) => ({ name: w.name, team: w.team, lead: w.lead });

  // What happened, in one word each.
  const WHAT = { ticket: 'Done', finished: 'Finished', decision: 'Decided', problem: 'A problem', question: 'Needs no answer any more' };
  let back = $state({}); // the decision that was taken back → '' while it goes out, or what came of it
  async function undo(id) {
    back = { ...back, [id]: 'Taking it back …' };
    const no = await takeBack(id);
    back = { ...back, [id]: no || 'Taken back. The agent undoes it where that is possible.' };
  }
  const older = $derived((home?.decided || []).filter((d) => !home.news.some((n) => n.id === d.id)));

  // What they have just kept stays here until they go, so that they can read where it lies.
  let kept = $state([]);
  const look = $derived([...(home?.look || []), ...(past ? [] : kept.filter((k) => !home?.look.some((l) => l.id === k.id) && (home?.all || k.team === home?.name)))].sort((a, b) => (a.at < b.at ? -1 : 1)));

  const waited = $derived.by(() => {
    const days = home?.waited || [], asked = days.reduce((n, d) => n + d.asked, 0), hours = days.reduce((n, d) => n + d.hours, 0);
    if (!asked && hours < 0.1) return '';
    const long = hours < 1 ? `${Math.max(1, Math.round(hours * 60))} minutes` : `${hours < 10 ? Math.round(hours * 10) / 10 : Math.round(hours)} hours`;
    return `In the last ${days.length} days you were asked ${asked === 1 ? 'once' : `${asked} times`}, and that waited ${long} in all.`;
  });
  const to = (id) => top?.querySelector(`#home-${id}`)?.scrollIntoView({ block: 'start', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
  const mostly = $derived(home && home.of > 0 && !home.all ? Math.floor((home.proven / home.of) * 100) : -1);
</script>

{#snippet ticket(t)}{#if t.url}<a href={t.url} target="_blank" rel="noopener noreferrer">#{t.number}</a>{:else}#{t.number}{/if}{#if t.title}{' '}{t.title}{/if}{/snippet}

{#snippet undoes(id)}{#if back[id] !== undefined}<span class="undone" role="status">{back[id]}</span>{:else}<button type="button" class="undo" onclick={() => undo(id)}>Take back</button>{/if}{/snippet}

<div class="home" bind:this={top} data-testid="home">
  <div class="sheet">
    <header>
      <h1>{!home ? 'Home' : home.all ? 'All projects' : home.name || 'Without a project'}</h1>
      {#if home?.names?.length > 1}
        <select aria-label="Project" value={home.all ? ALL : home.name} onchange={(e) => onproject(e.currentTarget.value === ALL ? null : e.currentTarget.value)}>
          <option value={ALL}>All projects</option>
          {#each home.names as name (name)}<option value={name}>{name || 'Without a project'}</option>{/each}
        </select>
      {/if}
    </header>

    {#if home}
      {#if hero && !home.all}{@render hero(home)}
      {:else}
        {#if past}<p class="hint">How it was: {whenWas(home.now)}.</p>{/if}
        <p class="says" data-testid="home-says">{home.says}</p>
        {#if mostly >= 0}<div class="far" role="img" aria-label={`${mostly} percent of the points are proven`}><i style:width={`${mostly}%`}></i></div>{/if}
        {#if home.guessed}<p class="hint">{home.guessed === 1 ? 'One point is a guess: that ticket has' : `${home.guessed} points are a guess: their tickets have`} no size yet.</p>{/if}
      {/if}
      {#if home.tickets === 'old'}<p class="hint" data-testid="home-old">The Git server does not answer. The tickets are as they were {when(home.tickets_read)}.</p>{/if}
      <div class="numbers">
        {#each [['you', home.for_you, 'for you'], ['work', home.at_work, 'at work'], ['look', home.to_look_at, 'to look at']] as [id, n, what] (id)}
          <button type="button" class:red={id === 'you' && n} onclick={() => to(id)} data-testid={`home-number-${id}`}><b>{n}</b> {what}</button>
        {/each}
      </div>
      {#if trouble}<p class="wrong" role="status">{trouble}</p>{/if}

      <div class="columns" class:one={home.all}>
        <div class="left">
          <section class="you" id="home-you" aria-labelledby="home-you-h">
            <h2 id="home-you-h">{past ? 'Waited for you then' : 'For you'} {#if home.for_you}<b class="count">{home.for_you}</b>{/if}</h2>
            {#if home.questions.length}
              <p class="hint">Only what nobody else can answer.</p>
              {#each home.questions as q (q.id)}<Question {q} who={whoIs(q.from, q.team)} when={when(q.at)} {past} {onsent} />{/each}
            {:else}
              <p class="none">{past ? 'Nothing.' : `Nothing waits for you.${home.at_work ? ' The team goes on.' : ''}`}</p>
            {/if}
            {#if waited}<p class="hint" data-testid="home-waited">{waited}</p>{/if}
          </section>

          {#if look.length || home.kept}
            <section class="look" id="home-look" aria-labelledby="home-look-h">
              <h2 id="home-look-h">To look at {#if home.look.length}<b class="count quiet">{home.look.length}</b>{/if}</h2>
              <ul class="lines">
                {#each look as l, i (l.id)}
                  <li><Look {l} who={whoIs(l.from, l.team)} when={when(l.at)} {past} opens={i < 3} onwho={() => onchat(l.from)} onkept={(k) => { kept = [...kept.filter((o) => o.id !== k.id), k]; onsent(); }} /></li>
                {/each}
              </ul>
              {#if !look.length}<p class="none">Nothing new.</p>{/if}
              {#if home.kept && !past}<Kept count={home.kept} {onsent} />{/if}
            </section>
          {/if}

          {#if home.all && home.projects.length}
            <section class="projects" aria-labelledby="home-projects-h">
              <h2 id="home-projects-h">Your projects</h2>
              <ul class="rows">
                {#each home.projects as p (p.name)}
                  <li>
                    <button type="button" class="row" onclick={() => { onproject(p.name); top?.scrollTo(0, 0); }} data-testid="home-project">
                      <Face chat={{ name: p.name || '?', team: p.name, lead: !!p.name }} size={36} />
                      <span class="text"><strong>{p.name || 'Without a project'}</strong><span>{p.says}</span></span>
                      {#if p.for_you}<b class="count" aria-label={`${p.for_you} for you`}>{p.for_you}</b>{/if}
                    </button>
                  </li>
                {/each}
              </ul>
            </section>
          {/if}

          <section class="work" id="home-work" aria-labelledby="home-work-h">
            <h2 id="home-work-h">{past ? 'In work then' : 'At work'}</h2>
            {#if home.work.length}
              <ul class="rows">
                {#each home.work as w (w.name)}
                  <li class="works" data-testid="home-works">
                    <Face chat={faceOf(w)} size={36} />
                    <div class="text">
                      <p><button type="button" class="name" title="See what it does" onclick={() => onwork(w.name)}>{whoIs(w.name, w.team)}</button>{#if w.model}{' '}<span>{w.model}</span>{/if}</p>
                      {#if w.ticket}<p>{@render ticket(w.ticket)}</p>{/if}
                      {#if past && w.since}<p class="step">since {when(w.since)}</p>
                      {:else if w.step}<p class="step">{inOneLine(w.step, 160)} <span>· {when(w.at)}</span></p>{/if}
                    </div>
                  </li>
                {/each}
              </ul>
            {:else}<p class="none">{past ? 'Nothing.' : 'Nobody is at work now.'}</p>{/if}
          </section>
        </div>

        <div class="right">
          {#if charts && !home.all}<div class="charts">{@render charts(home)}</div>{/if}
          <section class="news" aria-labelledby="home-news-h">
            <h2 id="home-news-h">{past ? 'What was new then' : home.first ? 'New in the last day' : `New since ${when(home.since)}`}</h2>
            {#if home.news.length}
              <ul class="lines">
                {#each home.news as n (n.id)}
                  <li data-testid="home-news">
                    <p><strong>{WHAT[n.kind] ?? n.kind}:</strong> {inOneLine(n.text)}{#if n.said}<br /><span class="why">{n.said}</span>{/if}</p>
                    <p class="by">
                      {#if n.by}<button type="button" onclick={() => onchat(n.by)}>{whoIs(n.by, n.team)}</button> ·{' '}{:else if home.all}{n.team} ·{' '}{/if}{when(n.at)}{#if n.ticket}&nbsp;· {#if n.ticket.url}<a href={n.ticket.url} target="_blank" rel="noopener noreferrer">#{n.ticket.number}</a>{:else}#{n.ticket.number}{/if}{/if}
                      {#if n.kind === 'decision' && !past}{@render undoes(n.id)}{/if}
                    </p>
                  </li>
                {/each}
              </ul>
              {#if home.more_news}<p class="hint">And {home.more_news} more. They stand in the chats and on the board.</p>{/if}
            {:else}<p class="none">Nothing has changed.</p>{/if}
            {#if older.length}
              <details>
                <summary>Decided for you before that: {older.length}</summary>
                <ul class="lines">
                  {#each older as d (d.id)}<li><p>{inOneLine(d.text)}</p><p class="by">{whoIs(d.from, d.team)} · {when(d.at)} {@render undoes(d.id)}</p></li>{/each}
                </ul>
              </details>
            {/if}
          </section>
        </div>
      </div>
    {:else if trouble}<p class="wrong" role="status">{trouble}</p>
      <button type="button" class="start" onclick={() => onsent()}>Try again</button>
    {:else}<p class="hint" role="status">Loading …</p>{/if}

    {#if home?.all && !home.projects.length}
      <p class="says">There is no project yet.</p>
      <button type="button" class="start" onclick={() => onchat('')}>Say what you want to get done</button>
    {/if}
  </div>
</div>

<style>
  .home { height: 100%; min-height: 0; overflow-y: auto; container-type: inline-size; background: var(--calm-surface); color: var(--calm-fg); }
  .sheet { box-sizing: border-box; max-width: 72rem; margin: 0 auto; padding: 1.3rem 1.6rem 3rem; }
  header { display: flex; align-items: center; justify-content: space-between; gap: 1rem; min-height: 2.4rem; }
  h1 { margin: 0; font-size: 0.95rem; font-weight: 600; color: var(--calm-fg-muted); overflow-wrap: anywhere; }
  h2 { display: flex; align-items: center; gap: 0.5rem; margin: 0 0 0.7rem; font-size: 1.05rem; font-weight: 700; letter-spacing: -0.01em; }
  p { margin: 0; }
  select { font: inherit; font-size: 0.9rem; font-weight: 600; max-width: 16rem; min-height: 44px; padding: 0.2rem 0.6rem; color: var(--calm-fg); background: var(--calm-surface); border: 1px solid var(--calm-border-strong); border-radius: 10px; }
  .says { max-width: 46rem; margin: 0.2rem 0 0.9rem; font-size: 1.55rem; font-weight: 700; line-height: 1.28; letter-spacing: -0.02em; overflow-wrap: anywhere; }
  .far { max-width: 46rem; height: 8px; margin: 0 0 0.9rem; border-radius: 4px; background: var(--calm-chip-hover); overflow: hidden; }
  .far i { display: block; height: 100%; border-radius: 4px; background: var(--calm-ok); }
  .numbers { display: flex; flex-wrap: wrap; gap: 0.5rem; margin: 0.4rem 0 1.6rem; }
  .numbers button { min-height: 44px; padding: 0 1rem; font: inherit; font-size: 0.92rem; color: var(--calm-fg); background: var(--calm-surface-2); border: 1px solid var(--calm-border); border-radius: 22px; cursor: pointer; }
  .numbers button:hover { background: var(--calm-chip-hover); }
  .numbers b { font-size: 1.05rem; }
  .numbers .red b { color: var(--calm-danger-text); }
  .columns { display: flex; flex-direction: column; gap: 2rem; }
  .left, .right { display: contents; }
  /* On a phone the state stands above who is at work. */
  .you { order: 1; } .look { order: 2; } .charts, .projects { order: 3; } .work { order: 4; } .news { order: 5; }
  section { min-width: 0; scroll-margin-top: 1rem; }
  @container (min-width: 60rem) {
    .columns { display: grid; grid-template-columns: minmax(0, 1.25fr) minmax(0, 1fr); gap: 3rem; align-items: start; }
    .left, .right { display: flex; flex-direction: column; gap: 2.2rem; min-width: 0; }
  }
  .count { display: inline-block; flex: 0 0 auto; min-width: 22px; box-sizing: border-box; padding: 0 0.4rem; line-height: 22px; border-radius: 11px; text-align: center; font-size: 0.8rem; font-weight: 700; color: var(--calm-on-primary); background: var(--calm-danger); }
  .count.quiet { color: var(--calm-fg); background: var(--calm-chip-hover); }
  .you :global(.question) { margin-top: 0.7rem; }
  .hint { margin: 0.7rem 0 0; font-size: 0.87rem; color: var(--calm-fg-muted); }
  .you h2 + .hint { margin-top: -0.35rem; }
  .none { color: var(--calm-fg-muted); }
  .wrong { margin: 0 0 1rem; color: var(--calm-danger-text); }
  ul { list-style: none; margin: 0; padding: 0; }
  .rows li + li { border-top: 1px solid var(--calm-border); }
  .row, .works { box-sizing: border-box; display: flex; align-items: flex-start; gap: 0.8rem; width: 100%; padding: 0.75rem 0; }
  .row { font: inherit; text-align: left; color: inherit; background: none; border: 0; cursor: pointer; }
  .row:hover strong { text-decoration: underline; }
  .text { flex: 1; min-width: 0; display: grid; gap: 0.15rem; font-size: 0.92rem; line-height: 1.45; overflow-wrap: anywhere; }
  .text span, .step { color: var(--calm-fg-muted); }
  .text strong { font-size: 0.97rem; }
  .name, .by button { padding: 0; font: inherit; color: inherit; background: none; border: 0; cursor: pointer; }
  .name { font-weight: 650; }
  .name:hover, .by button:hover { text-decoration: underline; }
  .lines li { padding: 0.65rem 0; border-top: 1px solid var(--calm-border); font-size: 0.93rem; line-height: 1.5; overflow-wrap: anywhere; }
  .lines li:first-child { border-top: 0; padding-top: 0; }
  .by, .why { font-size: 0.84rem; color: var(--calm-fg-muted); }
  .by { margin-top: 0.15rem; }
  .by .undo { margin-left: 0.6rem; min-height: 32px; padding: 0 0.8rem; font-weight: 600; color: var(--calm-fg); border: 1px solid var(--calm-border-strong); border-radius: 16px; }
  .by .undo:hover { background: var(--calm-chip); text-decoration: none; }
  .undone { margin-left: 0.6rem; font-weight: 600; color: var(--calm-fg); }
  a { color: var(--calm-accent-text); }
  details { margin-top: 0.8rem; }
  summary { min-height: 32px; font-size: 0.88rem; font-weight: 600; color: var(--calm-fg-muted); cursor: pointer; }
  details ul { margin-top: 0.5rem; }
  .start { min-height: 44px; padding: 0 1.2rem; font: inherit; font-weight: 600; color: var(--calm-on-primary); background: var(--calm-primary); border: 0; border-radius: 22px; cursor: pointer; }
  button:focus-visible, select:focus-visible, a:focus-visible, summary:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; border-radius: 8px; }
  @container (max-width: 40rem) {
    .sheet { padding: 0.8rem 1rem 2rem; }
    .says { font-size: 1.32rem; }
    .numbers { gap: 0.4rem; margin-bottom: 1.3rem; }
    .numbers button { flex: 1 1 auto; padding: 0 0.6rem; }
    .by .undo { min-height: 40px; }
  }
</style>
