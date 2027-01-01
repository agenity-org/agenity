<!--
  HomePage: how far the work is (docs/adr/0064, 0066). Progress says it for one project or for all of them; Quality what was proven and what the
  scores say; Speed and cost how fast it goes and what it takes. What waits for this person stands above all of it, and leads into the Inbox.

    project   '' for all of them
    tab       progress, quality or cost
    onopen    (number, project)   the sheet of a ticket
    onwork    begins new work
    pane      it stands beside others (Side by side): the tabs and what waits stand elsewhere there
-->
<script>
  import { tick } from 'svelte';
  import AsOf from '../../parts/AsOf.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Fold from '../../parts/Fold.svelte';
  import Page from '../../parts/Page.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { showAgent } from '../../frame/does.svelte.js';
  import { go, here, sift, to } from '../../lib/here.svelte.js';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { courseOf } from '../../lib/courses.svelte.js';
  import { cameAt } from '../../lib/kept.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { daysOn, isPast, moves, seen } from '../../lib/moment.svelte.js';
  import { SPANS, followNumbers, numbersAt } from '../../lib/numbers.svelte.js';
  import { choose, project as projects, projectName } from '../../lib/project.svelte.js';
  import { inIt, looksIn } from '../../lib/rights.svelte.js';
  import { size } from '../../lib/size.svelte.js';
  import { long } from '../../words/state.js';
  import { w } from '../../words/index.js';
  import Strip from '../inbox/Strip.svelte';
  import Faces from '../project/Faces.svelte';
  import ProjectPage from '../project/ProjectPage.svelte';
  import Paused from '../state/Paused.svelte';
  import Rests from '../state/Rests.svelte';
  import { restOf } from '../../lib/agentHalt.js';
  import Fell from '../state/Fell.svelte';
  import OneMoment from '../state/OneMoment.svelte';
  import WsCosts from '../ws/WsCosts.svelte';
  import Band from './Band.svelte';
  import OneProject from './OneProject.svelte';
  import Portfolio from './Portfolio.svelte';
  import News from './News.svelte';
  import Shapes from './Shapes.svelte';
  import Speed from './Speed.svelte';

  let { project = '', tab = 'progress', onopen = () => {}, onwork = () => {}, pane = false } = $props();
  const f = w.frame, n = w.home.numbers, t = w.home.page;
  const TABS = ['progress', 'quality', 'cost'].map((id) => ({ id, label: t.tabs[id], href: to('home', id) }));
  // With one project alone there is nothing to add up: it is what the page is about.
  const one = $derived(project || (projects.all.length === 1 ? projects.all[0] : ''));

  const numbers = followNumbers(() => one || null);
  const got = $derived(numbers.is), p = $derived(one ? got?.projects.find((x) => x.name === one) ?? null : null);
  // What the numbers above the picture are of: this project, or all of them as far as they can be added up.
  const sum = $derived(p ?? got?.together ?? (got?.projects.length === 1 ? got.projects[0] : null)), adds = $derived(sum && !sum.trouble ? sum : null);
  const bare = $derived(!!p && !got.past && (!!p.trouble || !p.tickets?.[1])); // nothing to count, so nothing to choose either
  const spans = $derived(got?.past ? SPANS.slice(1) : SPANS), span = $derived(spans.includes(here.asks.span) ? here.asks.span : spans[0]);
  const rests = $derived(live.sessions.filter((s) => (!one || s.team === one) && restOf(s) && !live.asksThere.some((a) => a.waits.includes(s.name))).map((s) => ({ ...restOf(s), team: s.team }))); // whoever cannot go on is part of how it goes
  const called = (name, team) => (one ? calledOf(name) : w.home.of(calledOf(name), projectName(team)));
  let wrong = $state(0); // things went wrong since they were here
  let room = $state(false);
  let news = $state();
  const again = () => { numbers.again(); news?.again(); };
  $effect(() => { if (!moves()) room = wrong > 0; });
  const toWrong = () => { const head = document.getElementById('home-wrong'); head?.scrollIntoView({ block: 'start' }); head?.focus({ preventScroll: true }); };
  const goesBack = () => { daysOn(-1, courseOf(one)?.course?.at[0]); tick().then(() => document.getElementById('a-day-earlier')?.focus({ preventScroll: true })); };
  const shows = $derived(!!got && (one ? !!p : got.projects.length > 0));
  $effect(() => { if (numbers.gone && project) choose('', { replace: true }); }); // there is no such project any more
</script>

<!-- What is of now is not there at an earlier moment. While a hand moves the point it keeps its room, so that the picture does not jump away from it. -->
{#snippet ofNow(it)}{#if !isPast() || moves()}<div class="now" class:hides={isPast()} inert={isPast()}>{@render it()}</div>{/if}{/snippet}
{#snippet strips()}<Strip {project} />{/snippet}
{#snippet strip()}{#if !pane}{@render ofNow(strips)}{/if}{#if room}<div class:hides={!wrong}>{@render leads()}</div>{/if}{/snippet}
{#snippet begins()}<Button sun sign="plus" label={f.newWork} onclick={onwork}>{size.tight ? f.newShort : f.newWork}</Button>{/snippet}
{#snippet clock()}<Button sign="past" label={w.state.goBack} onclick={goesBack} id="back-in-time" />{/snippet}
{#snippet actions()}
  {#if p && !bare}{@render ofNow(clock)}{/if}
  {#if p && inIt(one).length}<Faces people={inIt(one)} onclick={isPast() ? undefined : () => go(to('users', '', '', { project: one }))} />{/if}
  {#if shows || (!got && projects.all.length)}{@render ofNow(begins)}{/if}
{/snippet}
{#snippet halts()}
  {#if p && looksIn(one)}<p class="looks" role="status">{w.people.inProject.until}</p>{/if}
  <Paused project={one} />
  {#if rests.length}<Rests {rests} {called} />{/if}
  {#if p}<Fell team={one} />{/if}
{/snippet}
<!-- Below the picture nobody would see that something went wrong. While a hand moves the point it neither comes nor goes. -->
{#snippet leads()}<Button quiet onclick={toWrong} data-leads data-testid="home-went-wrong">{w.home.wentWrong(wrong)}</Button>{/snippet}
<!-- Asking again changes nothing, so it works at an earlier moment too. -->
{#snippet failed()}<div data-leads><Trouble title={n.failed} why={numbers.trouble} onagain={again} /></div>{/snippet}
{#snippet none()}<Empty title={f.noWork} action={pane || isPast() ? undefined : begins}>{f.noWorkWhy}</Empty>{/snippet}

<OneMoment>
  <Page title={one ? projectName(one) : n.title} says={adds && !bare && !numbers.waits ? n.left(adds.left, adds.of, adds.unit) : ''} tabs={pane ? [] : TABS} {tab} {strip} actions={pane ? undefined : actions} wide data-testid="home-page">
    {#if !seen()}<AsOf of={numbersAt(numbers.of ?? null)} at={cameAt(numbersAt(numbers.of ?? null))} />{/if}
    {#if !got}
      {#if numbers.trouble}{@render failed()}{:else}<Waiting what={n.what} rows={5} />{/if}
    {:else if !shows}{@render none()}
    {:else}
      {#if numbers.trouble}{@render failed()}{/if}
      {#if numbers.waits && !numbers.trouble}<div class="comes"><Waiting what={n.what} rows={0} /></div>{/if}
      <div class="shown" class:waits={numbers.waits} aria-busy={numbers.waits} data-testid="numbers">
        {#if tab === 'progress'}
          {#if !bare}<Band {got} sum={adds} {span} {spans} onspan={(id) => sift({ span: id === spans[0] ? '' : id })} />{/if}
          {@render ofNow(halts)}
          {#if p}{#key one}<OneProject {got} {p} {span} {bare} waits={numbers.waits} onticket={(number) => onopen(number, one)} />{/key}{:else}<Portfolio {got} {span} />{/if}
          {#if got.waits}
            <section aria-labelledby="home-others">
              <h2 id="home-others">{w.waits.title}</h2>
              <Rows><Row title={w.waits.home(got.waits)} more={got.waits.since ? w.waits.longest(long(Math.max(0, Date.parse(got.now) - Date.parse(got.waits.since))), projectName(got.waits.for)) : ''} href={to('waits')} data-testid="home-waits" /></Rows>
            </section>
          {/if}
          <News bind:this={news} project={one || null} quiet={!!numbers.trouble} bind:wrong />
        {:else if tab === 'cost'}<Speed {got} {p} />
        {:else if !p}<Shapes projects={got.projects} />{/if}
      </div>
      {#if one && projects.all.includes(one)}
        {#key `${one} ${tab}`}
          {#snippet its()}<ProjectPage part={tab} team={one} sessions={live.sessions} onpickagent={showAgent} onticket={(number) => onopen(number, one)} />{/snippet}
          {#if tab === 'quality'}{@render its()}
          {:else}<div class="more"><Fold title={tab === 'cost' ? n.allCost : n.all} says={tab === 'cost' ? n.allCostSays : n.allSays} level={2} open={here.asks.more === '1'} onopen={(open) => sift({ more: open ? '1' : '' })} data-testid="more">{@render its()}</Fold></div>{/if}
        {/key}
      {:else if !one && tab === 'cost'}<div class="more"><WsCosts /></div>{/if}
    {/if}
  </Page>
</OneMoment>

<style>
  .shown { --burn: var(--sun); display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s4); }
  :global([data-scheme='sun']) .shown { --burn: var(--ink); } /* yellow lines cannot be read on white */
  .waits > :global(:not(.panels)), .waits > :global(.panels > :not(.large)) { visibility: hidden; } /* nothing of one moment stands under another one. The picture has all of them, and a hand can be on it */
  .comes { position: absolute; }
  .now:empty { display: none; }
  .hides { visibility: hidden; }
  .more { margin-top: var(--s5); }
  .looks { margin: 0; color: var(--soft); }
  h2 { font-size: var(--name); }
</style>
