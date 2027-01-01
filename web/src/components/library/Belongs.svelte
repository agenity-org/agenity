<!--
  Belongs: one thing in the middle, above it what it names itself, below it what speaks of it. Each line has its word and
  its sentence. A tap on another one puts that one into the middle, a tap on the middle opens it.

    team, id
    ongo      (id) another one is in the middle
    onopen    (id) open this place
-->
<script>
  import Further from './Further.svelte';
  import Button from '../../parts/Button.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { untrack } from 'svelte';
  import { about, boxes, called, lines, opens, thing } from '../../lib/library.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  let { team, id, ongo = () => {}, onopen = () => {} } = $props();
  const t = w.library, FEW = 8, MANY = 50, SHOWN = 3;

  let has = $state(null), trouble = $state(''), all = $state(false), far = $state(false), trail = $state([]), turn = 0, went = '';
  async function read(limit) {
    const mine = ++turn;
    try { const answer = await ask(about(team, 'related', { id: thing(id), limit })); if (mine === turn) { has = answer; trouble = ''; } }
    catch (e) { if (mine === turn) trouble = e.message; }
  }
  // What stood there stays until the next is known, so nothing jumps.
  $effect(() => {
    team;
    if (thing(id) !== went) trail = []; // somebody else put it there: there is no way back
    went = thing(id);
    untrack(() => { all = false; read(FEW); });
  });

  $effect(() => onBack(() => read(all ? MANY : FEW)));

  const { up, down } = $derived(has ? boxes(has) : { up: [], down: [] });
  const every = $derived((has?.up.length || 0) + (has?.down.length || 0));
  const total = $derived(every + (has?.more || 0));
  const hidden = $derived(total > Math.min(up.length, SHOWN) + Math.min(down.length, SHOWN));
  function go(to) { trail = [...trail, { id: has.thing.id, title: called(has.thing) }].slice(-20); went = to; ongo(to); }
  function back() { const last = trail.at(-1); trail = trail.slice(0, -1); went = thing(last.id); ongo(last.id); }
  function more() { all = !all; if (all && has.more) read(MANY); }

  // The lines go from box to box, so they are drawn when the boxes stand.
  let map = $state(), width = $state(0), paths = $state([]), size = $state([0, 0]);
  const stacked = $derived(width > 0 && width < 600);
  function draw() {
    if (!map) return;
    const at = map.getBoundingClientRect(), box = (e) => { const b = e.getBoundingClientRect(); return { x: b.x - at.x, y: b.y - at.y, w: b.width, h: b.height }; };
    const middle = map.querySelector('[data-middle]');
    size = [at.width, at.height];
    paths = middle ? lines(box(middle), [...map.querySelectorAll('[data-box]')].map(box), stacked, getComputedStyle(map).direction === 'rtl') : [];
  }
  $effect(() => {
    if (!map) return;
    const seen = new ResizeObserver(() => { width = map.clientWidth; draw(); });
    seen.observe(map);
    document.fonts?.ready.then(draw);
    return () => seen.disconnect();
  });
  $effect(() => { has; stacked; draw(); });
</script>

{#snippet box(b, word)}
  <li data-box>
    <svelte:element this={b.there ? 'button' : 'div'} class="box" class:gap={!b.there} onclick={b.there ? () => go(thing(b.id)) : undefined} role={b.there ? 'button' : undefined}>
      <small>{word}</small><b>{called(b)}</b>{#if b.quote}<q>{b.quote}</q>{/if}{#if !b.there}<small>{t.notHere}</small>{/if}
    </svelte:element>
  </li>
{/snippet}

{#if trouble && !has}<Trouble title={t.mapFailed} why={trouble} onagain={() => read(FEW)} />
{:else if !has}<Waiting what={t.relations} rows={3} />
{:else}
  {#if trouble}<Trouble title={t.mapFailed} why={trouble} onagain={() => read(FEW)} />{/if}
  <div class="map" class:stacked bind:this={map} data-testid="library-map">
    <svg aria-hidden="true" viewBox="0 0 {size[0]} {size[1]}" width={size[0]} height={size[1]}>{#each paths as d}<path {d} />{/each}</svg>
    {#if up.length}<ul>{#each up.slice(0, SHOWN) as b (b.id)}{@render box(b, t.says[b.relation])}{/each}</ul>{/if}
    <svelte:element this={opens(has.thing) ? 'button' : 'div'} class="box middle" data-middle data-on="sun" onclick={opens(has.thing) ? () => onopen(has.thing.id) : undefined} role={opens(has.thing) ? 'button' : undefined}>
      <small>{t.kind(has.thing.kind)}</small><b>{called(has.thing)}</b>
    </svelte:element>
    {#if down.length}<ul>{#each down.slice(0, SHOWN) as b (b.id)}{@render box(b, t.isSaid[b.relation])}{/each}</ul>{/if}
  </div>
  {#if !every}<p class="alone">{t.alone}</p>{/if}
  <div class="then">
    {#if trail.length}<Button sign="back" onclick={back}>{t.back(trail.at(-1).title)}</Button>{/if}
    {#if hidden}<Button onclick={more} aria-expanded={all}>{all ? t.fewer : t.all(total)}</Button>{/if}
    {#if every}<Button onclick={() => (far = !far)} aria-expanded={far}>{far ? t.furtherClose : t.furtherOpen}</Button>{/if}
  </div>
  {#if far && every}<Further {team} id={has.thing.id} {onopen} />{/if}
  {#if all}
    <Rows label={t.together}>
      {#each [...has.up.map((l) => [t.says[l.kind], l.to, l]), ...has.down.map((l) => [t.isSaid[l.kind], l.from, l])] as [word, other, l], i (i)}
        <Row title={called(other)} more={t.line(word, l.quote)} onclick={other.there ? () => go(thing(other.id)) : undefined}>
          {#snippet tail()}{#if l.place}<Button sign="text" label={t.sentence} onclick={() => onopen(l.place)} />{/if}{/snippet}
        </Row>
      {/each}
    </Rows>
    {#if has.more}<p class="alone">{t.over(has.more)}</p>{/if}
  {/if}
  {#if has.alike?.length}
    <h3>{t.alike}</h3>
    <p class="how">{t.alikeHow}</p>
    <Rows label={t.alike}>
      {#each has.alike as a (a.id)}<Row title={called(a)} more={a.same ? t.same(a.same, a.of) : t.both(a.words)} onclick={() => onopen(a.id)} />{/each}
    </Rows>
  {/if}
{/if}

<style>
  .map { position: relative; display: grid; justify-items: center; gap: 44px; }
  svg { position: absolute; inset: 0; pointer-events: none; }
  path { fill: none; stroke: var(--ink); stroke-width: 2.5; }
  ul { position: relative; list-style: none; display: flex; justify-content: center; align-items: flex-end; gap: var(--s3); max-width: 100%; }
  .middle + ul { align-items: flex-start; }
  li { flex: 0 1 230px; min-width: 0; }
  .box { position: relative; display: block; width: 100%; min-height: var(--size-tap); padding: var(--s2) var(--s3); border: var(--size-stroke) solid var(--ink); background: var(--ground); color: var(--ink); text-align: start; overflow-wrap: anywhere; }
  button.box { cursor: pointer; }
  @media (hover: hover) { button.box:hover b { text-decoration: underline; text-underline-offset: 3px; } }
  .box small { display: block; font-size: var(--tiny); color: var(--soft); }
  .box b { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 3; line-clamp: 3; overflow: hidden; line-height: 1.25; }
  .box q { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 4; line-clamp: 4; overflow: hidden; margin-top: var(--s1); font-size: var(--small); line-height: 1.35; color: var(--soft); }
  .gap { border-style: dashed; border-color: var(--edge); }
  .middle { width: auto; max-width: min(100%, 340px); }
  .middle b { font-size: var(--name); }
  .stacked { justify-items: stretch; gap: var(--s4); padding-inline-start: 26px; }
  .stacked ul { flex-direction: column; align-items: stretch; }
  .stacked li { flex: 0 0 auto; }
  .stacked .middle { max-width: 100%; }
  .then { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s4); }
  .then:empty { display: none; }
  h3 { margin-top: var(--s5); font-size: var(--name); }
  .how { margin-bottom: var(--s2); color: var(--soft); font-size: var(--small); }
  .alone { margin-top: var(--s3); color: var(--soft); font-size: var(--small); }
</style>
