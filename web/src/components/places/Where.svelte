<!--
  Where: one line for each part of the work (docs/adr/0082): where it is now, and what else can be chosen. Each choice leads to the one place where it is set. What is
  set on this page opens in its line, all else has its own page. Every name comes from what is connected; a part that is not there says so.

    id    the line that the address names, #/places/all/checks, '' for none
-->
<script>
  import Icon from '../Icon.svelte';
  import Button from '../../parts/Button.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { boardAt, boardOf, followBoard } from '../../lib/board.svelte.js';
  import { codeOf } from '../../lib/git.js';
  import { go, here, to } from '../../lib/here.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { project, projectName } from '../../lib/project.svelte.js';
  import { ask, onSetupChanged, setupChanged } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import Set from '../settings/Set.svelte';
  import SetupPlaces from '../setup/SetupPlaces.svelte';
  import WsChecks from '../ws/WsChecks.svelte';
  import WsClusters from '../ws/WsClusters.svelte';

  let { id = '' } = $props();
  const t = w.places, FEW = 3, HERE = ['agents', 'checks', 'clusters']; // what is set on this page

  // What the daemon says. A part that cannot be read says so in its own line, and the others stand.
  const PATHS = { setup: '/setup', rounds: '/rounds', voice: '/voice' };
  let is = $state({ setup: null, rounds: null, voice: null, steps: null }), wrong = $state({});
  async function read(what, path = PATHS[what]) {
    try { const now = await ask(path); if (what !== 'steps' || path === stepsAt) is[what] = now; wrong[what] = ''; } catch (e) { wrong[what] = e.message; }
  }
  const all = () => Object.keys(PATHS).forEach((what) => read(what));
  $effect(() => { all(); return onBack(all); });
  $effect(() => onSetupChanged(() => read('setup')));

  // Where the code is and where a release goes belongs to a project: the one that is chosen, or the only one.
  const names = $derived(project.all.filter((one) => one !== 'default')), one = $derived(names.includes(here.project) ? here.project : names.length === 1 ? names[0] : '');
  const at = $derived(live.sessions.filter((s) => one && s.team === one && codeOf(s)).sort((a, b) => !!b.plan - !!a.plan)[0]), repo = $derived(codeOf(at)), board = $derived(boardAt(repo)), table = $derived(boardOf(board)?.value);
  const stepsAt = $derived(repo && `/steps?repo=${encodeURIComponent(repo)}`);
  $effect(() => followBoard(board));
  $effect(() => { is.steps = null; if (stepsAt) read('steps', stepsAt); });

  const CONNECT = { name: t.connectCluster, to: to('places', 'all', 'clusters'), last: true };
  const git = $derived.by(() => {
    const its = is.setup?.git, first = its?.accounts.find((a) => a.id === its.default), now = table?.server || (its && (first?.name ?? t.none.git));
    const bad = its?.accounts.filter((a) => a.trouble || a.ended).map((a) => (a.trouble ? t.silent(a.name) : t.signsIn(a.name))).join(' ');
    return { now, bad, others: [...(its?.accounts ?? []).map((a) => a.name).filter((name) => name !== now).map((name) => ({ name })), { name: t.connectGit, last: true }] };
  });
  const agents = $derived.by(() => {
    const places = is.setup?.places.all;
    return { now: places && (t.named(places.filter((p) => p.chosen).map((p) => p.name)) || t.none.agents), others: (places ?? []).filter((p) => !p.chosen).map((p) => ({ name: p.name, says: p.ready ? '' : p.id === 'here' ? t.notAllowed : t.notReady })) };
  });
  const checks = $derived.by(() => {
    const its = is.rounds;
    if (!its) return { others: [] };
    const now = its.off ? t.none.checks : t.runsAt(its), places = its.off ? [] : [t.itself(its), ...(its.clusters ?? []).map((c) => c.name)];
    return { now, bad: its.clusters?.find((c) => c.id === its.settings?.at)?.away, others: [...places.filter((name) => name !== now).map((name) => ({ name })), CONNECT] };
  });
  const tests = $derived.by(() => {
    const now = is.rounds && t.testsAt(is.rounds);
    return { now: is.rounds && (now || t.none.tests), others: now ? [{ name: t.withChecks }] : [CONNECT] };
  });
  const release = $derived(one
    ? { now: repo ? is.steps && table && (t.releasesTo(is.steps, table.steps) || t.none.release) : t.none.release, others: [{ name: t.atPipeline, to: to('board', 'pipeline') }] }
    : { now: names.length ? t.eachItself : t.none.release, to: to('board', 'pipeline'), others: names.map((name) => ({ name: projectName(name), to: to('board', 'pipeline', '', { project: name }) })) });
  const models = $derived.by(() => {
    const its = is.setup?.subscriptions.accounts, count = {};
    for (const a of its ?? []) if (!a.ended) count[a.name] = (count[a.name] ?? 0) + 1;
    const ended = its?.filter((a) => a.ended).length;
    return { now: its && (t.named(Object.entries(count).map(([name, n]) => t.times(name, n))) || t.none.models), bad: ended ? t.ended(ended) : '', others: [{ name: t.connectModels, last: true }] };
  });
  const voice = $derived.by(() => {
    const its = is.voice, there = (its?.voices ?? []).filter((v) => v.at.length), called = (half) => there.find((v) => v.id === its[half].voice)?.name ?? (its[half].name || t.none.voice);
    if (!its) return { others: [] };
    const now = its.listen.voice === its.speak.voice ? called('listen') : t.twoVoices(called('listen'), called('speak'));
    return { now, others: there.filter((v) => ![its.listen.voice, its.speak.voice].includes(v.id)).sort((a, b) => !!b.suggest - !!a.suggest).map((v) => ({ name: v.name })) };
  });
  const clusters = $derived({ now: is.rounds && (t.named((is.rounds.clusters ?? []).map((c) => c.name)) || t.none.clusters), bad: (is.rounds?.clusters ?? []).filter((c) => c.away).map((c) => t.away(c.name)).join(' '), others: [CONNECT] });

  const lines = $derived([
    { id: 'git', sign: 'project', of: 'setup', to: to('connectors'), ...git },
    { id: 'agents', sign: 'agents', of: 'setup', ...agents },
    { id: 'checks', sign: 'check', of: 'rounds', ...checks },
    { id: 'tests', sign: 'test', of: 'rounds', to: to('places', 'all', 'checks'), ...tests },
    { id: 'release', sign: 'news', of: 'steps', to: to('board', 'pipeline'), ...release },
    { id: 'models', sign: 'starred', of: 'setup', to: to('me', 'subscriptions'), ...models },
    { id: 'voice', sign: 'mic', of: 'voice', to: to('me', 'voice'), ...voice },
    { id: 'clusters', sign: 'cluster', of: 'rounds', ...clusters },
  ].map((l) => ({ ...l, to: l.to ?? to('places', 'all', l.id), shown: l.others.filter((o) => !o.last).slice(0, FEW), last: l.others.find((o) => o.last), left: l.others.filter((o) => !o.last).length - FEW })));

  // What stands in a line is made when it is opened first, and keeps what was written in it when another one opens: the command for a cluster is said only once.
  let was = $state({}), rows = $state({}), led = $state('');
  $effect.pre(() => { if (HERE.includes(id)) was[id] = true; });
  let mine = ''; // the line that the person has just opened by hand: it stands where it stood
  function turns(part) { mine = id === part ? '' : part; go(to('places', 'all', id === part ? '' : part), { replace: true }); }
  // What a link leads to comes into sight, also when what stands above it is still on its way and pushes it down.
  $effect(() => {
    const it = rows[id], byHand = mine === id;
    mine = '';
    if (!it || byHand) return;
    led = id;
    const show = () => it.scrollIntoView({ block: 'nearest' }), grows = new ResizeObserver(show), ends = () => { grows.disconnect(); clearTimeout(late); };
    for (const line of it.parentElement.children) grows.observe(line);
    const late = setTimeout(ends, 3000);
    window.addEventListener('wheel', ends, { once: true, passive: true }); window.addEventListener('touchmove', ends, { once: true, passive: true }); window.addEventListener('keydown', ends, { once: true });
    return () => { ends(); window.removeEventListener('wheel', ends); window.removeEventListener('touchmove', ends); window.removeEventListener('keydown', ends); };
  });
</script>

<div class="where" data-testid="where">
  <div class="line head" aria-hidden="true"><span></span><span>{t.part}</span><span>{t.now}</span><span>{t.orElse}</span><span></span></div>
  {#if !Object.values(is).some(Boolean) && !Object.values(wrong).some(Boolean)}<Waiting what={t.looks} rows={8} />{:else}
  <ul role="list" aria-label={t.tabs.all}>
    {#each lines as l (l.id)}
      {@const sets = HERE.includes(l.id)}
      <li data-part={l.id} class:led={!sets && id === l.id} bind:this={rows[l.id]}>
        <div class="line">
          <Icon name={l.sign} size={24} />
          <h2>
            <svelte:element this={sets ? 'button' : 'a'} role={sets ? 'button' : undefined} type={sets ? 'button' : undefined} href={sets ? undefined : l.to} aria-expanded={sets ? id === l.id : undefined} aria-controls={sets ? `place-in-${l.id}` : undefined}
              aria-current={!sets && id === l.id ? 'true' : undefined} onclick={sets ? () => turns(l.id) : undefined}><b id="place-{l.id}">{t.parts[l.id]}</b> <small>{t.about[l.id]}</small></svelte:element>
          </h2>
          <p class="now"><span class="heard">{t.now}: </span><b>{(wrong[l.of] && !l.now ? t.unread : l.now) || '…'}</b>{#if wrong[l.of] && !l.now}<small>{wrong[l.of]}</small>{:else if l.bad}<small class="bad">{l.bad}</small>{/if}</p>
          <p class="else">
            {#if l.shown.length || l.last}<span class="or">{t.orElse}: </span>{/if}
            {#each l.shown as o (o.name)}<span><Button quiet href={o.to ?? l.to}>{o.name}</Button>{#if o.says}<small>{o.says}</small>{/if}</span>{/each}
            {#if l.left > 0}<Button quiet href={l.to}>{t.more(l.left)}</Button>{/if}
            {#if l.last}<Button quiet href={l.last.to ?? l.to}>{l.last.name}</Button>{/if}
          </p>
          <span class="end" class:open={sets && id === l.id}><Icon name={sets ? 'down' : 'next'} size={20} /></span>
        </div>
        {#if sets}
          <div class="in" id="place-in-{l.id}" role="region" aria-labelledby="place-{l.id}" hidden={id !== l.id}>
            {#if was[l.id]}
              <Set>
                {#if l.id === 'agents'}<div class="part"><SetupPlaces onchange={setupChanged} /></div>
                {:else if l.id === 'checks'}<WsChecks bind:is={is.rounds} open={led === 'checks'} />
                {:else}<WsClusters onchange={() => read('rounds')} />{/if}
              </Set>
            {/if}
          </div>
        {/if}
      </li>
    {/each}
  </ul>
  {/if}
</div>

<style>
  .where { container: where / inline-size; }
  ul { margin: 0; padding: 0; list-style: none; border-bottom: 1px solid var(--line); }
  li { border-top: 1px solid var(--line); }
  .line { position: relative; display: grid; grid-template-columns: 24px minmax(12rem, 4fr) minmax(0, 4fr) minmax(0, 7fr) 20px; align-items: center; column-gap: var(--s4); min-height: 64px; padding: var(--s1) var(--s2); }
  .line > :global(svg), .end { color: var(--soft); }
  .head { min-height: 32px; padding-block: 0; color: var(--soft); font-size: var(--small); }
  .led .line { background: var(--tint); box-shadow: inset 4px 0 0 var(--ink); }
  h2 { margin: 0; font-size: inherit; line-height: inherit; font-weight: inherit; }
  h2 > :global(*) { display: grid; width: 100%; min-height: var(--size-tap); align-content: center; padding: 0; border: 0; background: none; color: inherit; font: inherit; text-align: start; text-decoration: none; cursor: pointer; }
  /* The whole line opens it; what can be chosen lies above that. */
  h2 > :global(*)::after { content: ''; position: absolute; inset: 0; }
  h2 > :global(:focus-visible) { outline: none; }
  h2 > :global(:focus-visible)::after { outline: var(--size-ring) solid var(--ink); outline-offset: -3px; }
  @media (hover: hover) { .line:not(.head):hover h2 b { text-decoration: underline; text-underline-offset: 3px; } }
  p { margin: 0; min-width: 0; overflow-wrap: anywhere; }
  small { display: block; color: var(--soft); font-size: var(--small); font-weight: var(--w-text); }
  .bad { color: var(--red); }
  .else { display: flex; flex-wrap: wrap; align-items: center; column-gap: var(--s4); }
  .else > span:not(.or) { display: inline-flex; align-items: baseline; gap: var(--s2); }
  .else > :global(.quiet), .else > span > :global(.quiet) { z-index: 1; margin-block: 0; font-weight: var(--w-text); }
  .or { display: none; color: var(--soft); font-size: var(--small); }
  .end { display: grid; transition: transform var(--quick); }
  .end.open { transform: rotate(180deg); }
  .in { padding: var(--s2) var(--s2) var(--s4) calc(24px + var(--s4) + var(--s2)); }
  @container where (max-width: 799px) {
    .head { display: none; }
    .line { grid-template-columns: 24px minmax(0, 1fr) 20px; column-gap: var(--s3); padding: var(--s2) 0; }
    .line > :global(svg), h2, .end { grid-row: 1; }
    h2 { grid-column: 2; }
    .end { grid-column: 3; }
    .now, .else { grid-column: 2 / -1; }
    .or { display: inline; }
    .led .line { padding-inline: var(--s3) 0; }
    .in { padding-inline: 0; }
  }
</style>
