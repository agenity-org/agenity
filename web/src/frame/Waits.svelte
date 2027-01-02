<!--
  Waits: which project waits for which other one, since when and for what, the longest first (docs/adr/0054). For all projects, or for one of them. An ask is
  one row, and opens all that is known of it: the whole text, how it stands, and which ticket stands still because of it. What it says and in which order
  says the daemon (GET /api/v1/asks).
-->
<script>
  import { tick } from 'svelte';
  import AsOf from '../parts/AsOf.svelte';
  import Button from '../parts/Button.svelte';
  import Card from '../parts/Card.svelte';
  import Empty from '../parts/Empty.svelte';
  import Row from '../parts/Row.svelte';
  import Rows from '../parts/Rows.svelte';
  import Trouble from '../parts/Trouble.svelte';
  import Waiting from '../parts/Waiting.svelte';
  import { askAsks, asksAt, asksOf, followAsks } from '../lib/asks.svelte.js';
  import { here, stays, to } from '../lib/here.svelte.js';
  import { inOneLine, whenWas } from '../lib/home.svelte.js';
  import { isPast } from '../lib/moment.svelte.js';
  import { projectName } from '../lib/project.svelte.js';
  import { long } from '../words/state.js';
  import { w } from '../words/index.js';
  import { ticketLink } from './does.svelte.js';
  import Head from './Head.svelte';

  const t = w.waits, SOME = 10, FEW = 3;
  const one = $derived(here.project), path = $derived(asksAt(one));
  $effect(() => followAsks(path));
  const is = $derived(asksOf(path)), all = $derived(is?.value);
  let now = $state(Date.now());
  $effect(() => { const each = setInterval(() => (now = Date.now()), 30_000); return () => clearInterval(each); });

  let only = $state(''), every = $state(false), names = $state(false); // only what waits for this project; and all asks, all projects, not just the first ones
  $effect.pre(() => { one; only = ''; every = names = false; });
  $effect(() => { if (only && all && !all.for?.some((p) => p.project === only)) only = ''; }); // nobody waits for it any more
  const lists = $derived(!all ? [] : one
    ? [{ title: t.ours(projectName(one)), rows: all.open.filter((a) => a.from === one) }, { title: t.theirs(projectName(one)), rows: all.open.filter((a) => a.to === one) }]
    : [{ title: only ? t.openFor(projectName(only)) : t.open, rows: all.open.filter((a) => !only || a.to === only) }]);
  const first = (rows) => (every || rows.length < SOME + 3 ? rows : rows.slice(0, SOME)); // two more are no reason for a button
  const byId = $derived(new Map(all?.open.map((a) => [a.id, a])));

  const lasted = (at, until = now) => long(Math.max(0, new Date(until) - new Date(at)));
  const time = (at) => whenWas(at, now, true);
  const link = (number, title, project) => ticketLink({ number, title }, project);

  let opened = $state(''); // the one row that shows all of it
  const opens = (id) => () => (opened = opened === id ? '' : id);

  /** To an ask of this page, also when it is not one of the first. */
  async function leads(id) {
    only = ''; every = true; opened = id;
    await tick();
    const row = document.getElementById(id);
    row?.scrollIntoView({ block: 'center' });
    row?.focus({ preventScroll: true });
  }
  async function showsAll(rows) {
    every = true;
    await tick();
    document.getElementById(rows[SOME]?.id)?.focus({ preventScroll: true });
  }
  let forWhom = $state();
  async function showsNames() {
    names = true;
    await tick();
    forWhom?.querySelectorAll('button')[FEW]?.focus();
  }
</script>

{#snippet ask(a)}
  <div class="ask" data-testid="ask-more">
    <p>{t.stands(a, projectName(a.to), time)}</p>
    {#if a.why}<p><b>{t.why}</b> {a.why}</p>{/if}
    {#if a.meanwhile}<p><b>{t.meanwhile}</b> {a.meanwhile}</p>{/if}
    {#if a.need}<p>{new Date(a.need) < now ? t.needOver(time(a.need)) : t.need(time(a.need))}</p>{/if}
    {#if a.with}<p>{t.same(projectName(a.to))}</p>{/if}
    <p class="to">
      {#if a.ticket}<a {...link(a.ticket, a.title, a.from)}>{t.still(a.title, a.ticket)}</a>{:else}<span class="soft">{t.goesOn}</span>{/if}
      {#if a.work}<a {...link(a.work, a.work_title, a.to)}>{t.work(a.work_title, a.work, projectName(a.to))}</a>{/if}
    </p>
  </div>
{/snippet}

<div class="waits" {@attach stays('waits')} data-testid="waits">
  <Head title={t.title} back={{ to: to('home'), name: w.frame.home }} />
  <div class="in">
    {#if !all}
      {#if is?.failed}<Trouble title={t.failed} why={is.failed} onagain={() => askAsks(path)} />{:else}<Waiting what={t.the} rows={4} />{/if}
    {:else}
      {#if is.failed}<Trouble title={t.failed} why={is.failed} onagain={() => askAsks(path)} />{:else}<AsOf of={path} at={is.at} />{/if}
      {#if isPast()}<p class="soft">{w.board.asItIsNow}</p>{/if}
      {#if all.short?.open}<p class="says" data-testid="waits-says">{t.says(all.short, lasted(all.short.since ?? now), projectName(all.short.for))}</p>{/if}

      {#each all.circles as circle (circle.join())}
        <div class="circle">
          <Card title={t.circle} data-testid="waits-circle">
            <p>{t.circleSays(circle.map((id) => projectName(byId.get(id)?.from)))}</p>
            <ul role="list" aria-label={t.circleAsks}>
              {#each circle.map((id) => byId.get(id)).filter(Boolean) as a (a.id)}<li><Button quiet onclick={() => leads(a.id)}>{projectName(a.to)}: {a.what.length > 70 ? `${a.what.slice(0, 70).replace(/\s\S*$/, '')} …` : a.what}</Button></li>{/each}
            </ul>
          </Card>
        </div>
      {/each}

      {#if all.for?.length > 1}
        <section aria-labelledby="waits-for" bind:this={forWhom}>
          <h2 id="waits-for">{t.forWhom}</h2>
          <Rows>
            {#each names ? all.for : all.for.filter((p, i) => i < FEW || p.project === only) as p (p.project)}<Row title={projectName(p.project)} more={t.waitFor(p.asks, p.tickets, lasted(p.since))} current={only === p.project} aria-pressed={only === p.project} onclick={() => { only = only === p.project ? '' : p.project; every = false; }} data-testid="waits-project" />{/each}
          </Rows>
          {#if all.for.length > FEW && !names}<Button onclick={showsNames}>{t.allProjects(all.for.length)}</Button>{/if}
        </section>
      {/if}

      {#if !all.open.length}<Empty title={one ? t.noneOf(projectName(one)) : t.none}>{t.noneWhy}</Empty>{/if}
      {#each lists as { title, rows } (title)}
        {#if rows.length}
          <section aria-label={title}>
            <div class="top"><h2>{title} <span class="n">{rows.length}</span></h2>{#if only}<Button onclick={() => (only = '')}>{t.all}</Button>{/if}</div>
            <Rows>
              {#each first(rows) as a (a.id)}
                {@const shows = opened === a.id}
                {#snippet since()}<span class="soft">{t.since(lasted(a.at))}</span>{/snippet}
                <Row title={t.waits(projectName(a.from), projectName(a.to))} more={shows ? a.what : inOneLine(a.what)} clip={!shows} tail={since} onclick={opens(a.id)} aria-expanded={shows} id={a.id} data-testid="ask">{#if shows}{@render ask(a)}{/if}</Row>
              {/each}
            </Rows>
            {#if first(rows).length < rows.length}<Button onclick={() => showsAll(rows)}>{t.more40(rows.length - SOME)}</Button>{/if}
          </section>
        {/if}
      {/each}

      {#if all.over.length}
        <details class="long">
          <summary>{t.over} <span class="n">{all.over.length}</span></summary>
          <Rows label={t.over}>
            {#each all.over as a (a.id)}
              {@const shows = opened === a.id}
              {#snippet when()}<span class="soft">{time(a.ended)}</span>{/snippet}
              <Row title={`${projectName(a.from)}: ${t.how(a, projectName(a.to))}`} more={shows ? a.what : [a.what, a.said].filter(Boolean).map((text) => inOneLine(text)).join(' · ')} clip={!shows} tail={when} onclick={opens(a.id)} aria-expanded={shows} data-testid="ask-over">
                {#if shows && (a.said || a.ticket)}
                  <div class="ask">
                    {#if a.said}<p class="said">{a.said}</p>{/if}
                    {#if a.ticket}<p class="to"><a {...link(a.ticket, a.title, a.from)}>{a.title ? `“${a.title}”` : w.board.ticket(a.ticket)}</a></p>{/if}
                  </div>
                {/if}
              </Row>
            {/each}
          </Rows>
        </details>
      {/if}

      {#if all.offers.length}
        <section aria-labelledby="waits-offers">
          <h2 id="waits-offers">{t.offers}</h2>
          <p class="soft">{t.offersWhy}</p>
          <Rows>{#each all.offers as o (o.project)}{@const shows = opened === `offer-${o.project}`}<Row title={projectName(o.project)} more={shows ? o.text : inOneLine(o.text)} clip={!shows} onclick={opens(`offer-${o.project}`)} aria-expanded={shows} />{/each}</Rows>
        </section>
      {/if}
    {/if}
  </div>
</div>

<style>
  .waits { flex: 1; min-height: 0; overflow-y: auto; }
  .in { max-width: 48rem; padding: var(--s3) var(--side) var(--s6); }
  section, .long { margin-top: var(--s5); }
  h2 { margin: 0 0 6px; font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); }
  .n { color: var(--soft); font-weight: var(--w-text); font-variant-numeric: tabular-nums; }
  .top { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 var(--s3); }
  p { margin: 0; }
  .soft { color: var(--soft); }
  span.soft { font-size: var(--small); }
  .says { font-size: 1.0625rem; }
  .circle { margin-top: var(--s4); }
  .circle ul { list-style: none; margin: var(--s2) 0 0; padding: 0; }
  .circle ul :global(button) { text-align: start; }
  .ask { display: grid; gap: 4px; overflow-wrap: anywhere; }
  .said { white-space: pre-line; }
  .to { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--s4); }
  .to a { display: inline-flex; align-items: center; min-height: var(--size-tap); color: var(--ink); text-underline-offset: 3px; }
  summary { min-height: var(--size-tap); display: flex; align-items: center; gap: var(--s2); cursor: pointer; }
  summary::before { content: ''; flex: 0 0 auto; width: 7px; height: 7px; border: solid currentColor; border-width: 0 2px 2px 0; transform: rotate(-45deg); }
  details[open] > summary::before { transform: rotate(45deg); }
  .long > summary { font-size: var(--title); font-weight: var(--w-head); }
</style>
