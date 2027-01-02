<!--
  Loose: what belongs to no project, sorted by the daemon (docs/adr/0083). Each row says how many of the whole it is, what they have in common, and where
  they would go; one yes is for all of them. It opens what they are, and another place for them. Below stands what was said, and each of it can be taken back. Agents in no project that have nothing to do
  are a row too: stopped, and started again.

    onwork   New work opens: they become a project
-->
<script>
  import { tick, untrack } from 'svelte';
  import AsOf from '../../parts/AsOf.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { artifactNews } from '../../lib/artifacts.svelte.js';
  import { to } from '../../lib/here.svelte.js';
  import { whenWas } from '../../lib/home.svelte.js';
  import { cameAt, known } from '../../lib/kept.svelte.js';
  import { callAgent, isStopped } from '../../lib/lifecycle.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { live, refresh } from '../../lib/live.svelte.js';
  import { puts, takesAlong, takesBack } from '../../lib/loose.svelte.js';
  import { people } from '../../lib/people.svelte.js';
  import { project, projectName } from '../../lib/project.svelte.js';
  import { mayIn } from '../../lib/rights.svelte.js';
  import { flash } from '../../lib/says.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { size } from '../../lib/size.svelte.js';
  import { say, w } from '../../words/index.js';

  let { onwork = () => {} } = $props();
  const t = w.loose, PATH = '/loose', HOUR = 3600;

  let has = $state.raw(known(PATH)?.value ?? null), trouble = $state(''), busy = $state(''), opened = $state(''), asks = $state.raw(null), top = $state(), turn = 0;
  async function read() {
    const mine = ++turn;
    try { const answer = await ask(PATH); if (mine === turn) { has = answer; trouble = ''; } } catch (e) { if (mine === turn) trouble = e.message; }
  }
  $effect(() => { artifactNews(); untrack(read); });
  $effect(() => onBack(read));

  const keyOf = (p) => [p.why, p.project, p.word, p.person].join(' ');
  const titleOf = (p) => t.title[p.why](p);
  const projects = $derived(project.all.filter((p) => p !== 'default' && mayIn(p, 'work.order'))), others = $derived(people().people.filter((p) => !p.out && !p.me));
  /** Where they would go: a place, or New work. Of what stays with its person nothing is proposed. */
  const PLACE = { name: (p) => ({ project: p.project }), tickets: (p) => ({ project: p.project }), gone: () => ({ person: '' }), old: () => ({ away: true }), together: () => null };

  // What was pressed is gone: the keyboard goes where one can take it back, or to what came back.
  const keyboardTo = async (...these) => { await tick(); these.map((one) => top?.querySelector(one)).find(Boolean)?.focus(); };
  async function does(key, call, ...then) {
    if (busy) return;
    busy = key;
    let isDone = true;
    try { await call(); } catch (e) { isDone = false; flash(e.message); }
    await read();
    busy = '';
    if (isDone) keyboardTo(...then);
  }
  function yes(pile, place) {
    asks = null;
    if (!place) { takesAlong(pile); onwork(); return; }
    does(keyOf(pile), () => puts(pile.things, place), '[data-said] button');
  }
  const back = (said) => does(said.id, async () => { const n = await takesBack(said.id); flash(n < said.n ? t.someBack(n, said.n) : t.isBack(n)); }, '.row button', '[data-said] button');

  // Agents in no project. What they are is in the list of the agents, and nothing about them is kept here.
  const alone = $derived(live.sessions.filter((s) => (!s.team || s.team === 'default') && !s.external && s.agent !== 'external-a2a'));
  const quiet = $derived(alone.filter((s) => !s.exited && s.live !== false && !s.coming_back && !s.halt && s.idle_seconds >= HOUR)), stopped = $derived(alone.filter(isStopped));
  const all = (these, kind, ...then) => does('agents', async () => {
    const wrong = [];
    for (const s of these) { const why = await callAgent(s.name, kind); if (why) wrong.push(why); }
    await refresh();
    if (wrong.length) throw new Error(wrong[0]);
  }, ...then);
  const piles = $derived(has?.piles ?? []), said = $derived(has?.said ?? []);
</script>

{#snippet number(n, of)}<span class="n"><b>{say(n)}</b> <small>{t.of(say(of))}</small></span>{/snippet}

{#snippet acts(p)}
  {#if t.yes[p.why]}{@const does = t.yes[p.why](projectName(p.project))}<Button label={t.about(does, titleOf(p), p.things.length)} busy={busy === keyOf(p)} onclick={() => yes(p, PLACE[p.why](p))}>{does}</Button>
  {:else}{@render elsewhere(p, t.where)}{/if}
{/snippet}

{#snippet elsewhere(p, says)}<Button label={t.about(says, titleOf(p), p.things.length)} onclick={() => (asks = p)}>{says}</Button>{/snippet}

{#snippet stops()}<Button busy={busy === 'agents'} onclick={() => all(quiet, 'stop', '[data-stopped] button')}>{quiet.length === 1 ? t.stopOne : t.stop}</Button>{/snippet}

<div class="loose" bind:this={top} data-testid="loose">
  {#if !has && trouble}<Trouble title={t.failed} why={trouble} onagain={read} />
  {:else if !has}<Waiting what={t.looking} rows={5} />
  {:else}
    <AsOf of={PATH} at={cameAt(PATH)} />
    {#if trouble}<Trouble title={t.failed} why={trouble} onagain={read} />{/if}
    {#if piles.length || quiet.length}
      <Rows label={t.list}>
        {#each piles as p (keyOf(p))}
          {@const key = keyOf(p)}{@const shows = opened === key}{@const other = !!t.yes[p.why]}{@const opens = other || p.shown.length > 0}
          <Row title={titleOf({ ...p, project: projectName(p.project) })} more={size.tight && opens && !shows ? '' : t.why[p.why]} clip={opens && !shows} onclick={opens ? () => (opened = shows ? '' : key) : undefined} aria-expanded={opens ? shows : undefined} data-why={p.why}>
            {#snippet lead()}{@render number(p.things.length, has.total)}{/snippet}
            {#snippet tail()}{@render acts(p)}{/snippet}
            {#if shows && p.shown.length}
              <ul class="things" role="list" aria-label={titleOf(p)}>
                {#each p.shown as a (a.id)}<li><a href={to('library', 'artifacts', a.id)}>{a.title}</a><small>{w.artifacts.kind(a.kind)}, {whenWas(a.changed)}</small></li>{/each}
                {#if p.things.length > p.shown.length}<li><small>{t.more(say(p.things.length - p.shown.length))}</small></li>{/if}
              </ul>
            {/if}
            {#if shows && other}<div class="acts">{@render elsewhere(p, t.other)}</div>{/if}
          </Row>
        {/each}
        {#if quiet.length}
          {@const shows = opened === 'agents'}
          <Row title={t.agents} more={size.tight && !shows ? '' : t.agentsWhy} onclick={size.tight ? () => (opened = shows ? '' : 'agents') : undefined} aria-expanded={size.tight ? shows : undefined} data-why="agents">
            {#snippet lead()}{@render number(quiet.length, alone.length)}{/snippet}
            {#snippet tail()}{@render stops()}{/snippet}
          </Row>
        {/if}
      </Rows>
    {:else}<Empty title={t.none}>{t.noneWhy}</Empty>{/if}

    {#if said.length || stopped.length}
      <section aria-labelledby="loose-sorted">
        <h2 id="loose-sorted">{t.sorted}</h2>
        <ul class="said" role="list">
          {#each said as one (one.id)}{@const words = t.said({ ...one, project: one.project && projectName(one.project) })}
            <li data-said={one.id}><span>{words}<small>{whenWas(one.at)}</small></span><Button quiet label={`${t.back}: ${words}`} busy={busy === one.id} onclick={() => back(one)}>{t.back}</Button></li>
          {/each}
          {#if stopped.length}<li data-stopped><span>{t.stopped(stopped.length)}</span><Button quiet label={`${t.again}: ${t.stopped(stopped.length)}`} busy={busy === 'agents'} onclick={() => all(stopped, 'start', '.row:has([data-why="agents"]) button', '.row button')}>{t.again}</Button></li>{/if}
        </ul>
      </section>
    {/if}
  {/if}
</div>

{#if asks}
  <Sheet title={t.whereTo(asks.things.length)} kicker={titleOf(asks)} onclose={() => (asks = null)} data-testid="where-to">
    <Rows label={t.whereTo(asks.things.length)}>
      {#if asks.why === 'gone'}<Row title={t.toMe} more={t.toMeWhy} onclick={() => yes(asks, { person: '' })} />{/if}
      {#each projects as p, i (p)}<Row title={projectName(p)} more={i ? '' : t.toProject} onclick={() => yes(asks, { project: p })} />{/each}
      {#each others as p, i (p.id)}<Row title={p.shown} more={i ? '' : t.toPerson} onclick={() => yes(asks, { person: p.id })} />{/each}
      <Row title={t.newProject} more={t.newProjectWhy} onclick={() => yes(asks, null)} />
      <Row title={t.away} more={t.awayWhy} onclick={() => yes(asks, { away: true })} />
    </Rows>
  </Sheet>
{/if}

<style>
  .loose { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s5); }
  .n { display: grid; min-width: 3.5rem; line-height: 1.2; }
  .n b { font-size: 1.375rem; font-weight: var(--w-head); font-variant-numeric: tabular-nums; }
  small { color: var(--soft); font-size: var(--small); }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); padding-inline-start: calc(3.5rem + var(--s3)); }
  .things { margin: 0; padding: 0 0 0 calc(3.5rem + var(--s3)); list-style: none; }
  .things li { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--s3); min-height: var(--size-tap); overflow-wrap: anywhere; }
  .things a { display: inline-flex; align-items: center; min-height: var(--size-tap); color: inherit; }
  h2 { margin: 0 0 var(--s2); font-size: 1rem; font-weight: var(--w-strong); }
  .said { margin: 0; padding: 0; list-style: none; }
  .said li { display: flex; align-items: center; justify-content: space-between; gap: var(--s3); min-height: 52px; border-top: 1px solid var(--line); }
  .said span { min-width: 0; overflow-wrap: anywhere; }
  .said span > small { margin-inline-start: var(--s2); }
  .said :global(.button) { flex: none; }
</style>
