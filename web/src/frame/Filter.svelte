<!--
  Filter: the one filter of Agenity (docs/adr/0074). In the bar stands what is chosen, each with a cross; one tap opens what there is to choose: the
  project first, then what the page below hands in (lib/filter.svelte.js). Two letters find any of it, and Enter takes the first.

    phone   there is room for one name, and the list comes from below
-->
<script>
  import { untrack } from 'svelte';
  import Icon from '../components/Icon.svelte';
  import Badge from '../parts/Badge.svelte';
  import Button from '../parts/Button.svelte';
  import Empty from '../parts/Empty.svelte';
  import Find from '../parts/Find.svelte';
  import Popover from '../parts/Popover.svelte';
  import ProjectMark from '../parts/ProjectMark.svelte';
  import { PLACES } from '../lib/address.js';
  import { inbox } from '../lib/chats.svelte.js';
  import { filter } from '../lib/filter.svelte.js';
  import { go, here, to } from '../lib/here.svelte.js';
  import { star, starred } from '../lib/me.svelte.js';
  import { project, projectName } from '../lib/project.svelte.js';
  import { say, w } from '../words/index.js';
  import { newWork } from './does.svelte.js';

  let { phone = false } = $props();
  const f = w.frame, t = w.filter, PROJECT = 'project', MANY = 5, FEW = 3;

  // ─── what there is to choose ─────────────────────────────────────
  const page = $derived(PLACES[here.under.place]), one = $derived(!!page.one || filter.one);
  const now = $derived(one ? project.now : here.project), several = $derived(project.all.length > 1);
  const waitsIn = (name) => inbox().projects[name] ?? 0;
  const inWords = (name) => (waitsIn(name) ? f.waitsIn(projectName(name), waitsIn(name)) : undefined);
  /** The same page for another project, and what else is chosen stays. Where a page is about one project only, all of them are at Home. */
  function leadsTo(name) {
    const { place, what, part } = here.under;
    if (!name && one) return to('home', '', '', { project: '' });
    if (place === 'agents' && part && !['room', 'list'].includes(what)) return to('agents', what === 'terminal' ? what : '', '', { ...filter.stays, project: name }); // another project has other agents
    return to(place, page.tabs ? what : '', '', { ...filter.stays, project: name });
  }
  const projects = $derived({ id: PROJECT, label: f.project, value: now, usual: '', chosen: !!now, says: now && projectName(now), options: project.all.map((id) => ({ id, label: projectName(id) })), take: (name) => go(leadsTo(name)) });
  const kinds = $derived([projects, ...filter.kinds.filter((kind) => !kind.order)]), orders = $derived(filter.kinds.filter((kind) => kind.order));
  const word = $derived(kinds.find((kind) => kind.word)), chosen = $derived(kinds.filter((kind) => kind.chosen));
  const last = $derived(project.used.filter((name) => name !== now).slice(0, FEW - 1)), first = $derived(last.length ? last : starred(project.all).filter((name) => name !== now).slice(0, FEW));
  // The Board is of one project: there is another one for it, but not none.
  const canGo = (kind) => kind.id !== PROJECT || !one;
  const canClear = $derived(chosen.some(canGo));
  function clear() {
    for (const kind of chosen) if (kind.id !== PROJECT) kind.take(kind.usual);
    if (now && !one) go(leadsTo(''));
    close();
  }

  // ─── the bar ─────────────────────────────────────────────────────
  let room = $state(0);
  const fits = $derived(Math.max(1, Math.floor((room - 150) / 150))), inBar = $derived(chosen.slice(0, fits));

  // ─── the list ────────────────────────────────────────────────────
  let open = $state(''), at = $state.raw(null), looks = $state(''); // '' closed, 'all', or the ID of the kind whose options stand there
  const kind = $derived(open && open !== 'all' ? kinds.find((one_) => one_.id === open) : null);
  function show(e, which) {
    const r = e.currentTarget.closest('.token, .filter').getBoundingClientRect();
    at = { x: r.left, y: r.bottom + 6 };
    shows(which);
  }
  const shows = (which) => { open = which; looks = ''; };
  const close = () => { open = ''; looks = ''; };
  $effect(() => { void here.place; untrack(close); }); // a link in the list closes it by itself

  /** How well a name fits: where a word of it begins like this, better than somewhere in it. */
  const fitsTo = (text, asked) => { const i = text.toLowerCase().indexOf(asked); return i < 0 ? 0 : !i || /[\s\-./#]/.test(text[i - 1]) ? 2 : 1; };
  const found = $derived.by(() => {
    const asked = looks.trim().toLowerCase();
    if (!asked) return [];
    const values = (kind ? [kind] : [...kinds, ...orders]).flatMap((of) => of.options?.map((o) => ({ of, o, label: o.label, good: fitsTo(o.label, asked) || fitsTo(o.id, asked) })) ?? []);
    const names = kind ? [] : kinds.filter((of) => !of.word).map((of) => ({ of, label: of.label, good: fitsTo(of.label, asked) }));
    return [...[...values, ...names].filter((is) => is.good).sort((a, b) => b.good - a.good).slice(0, 12), ...(word && !kind ? [{ of: word, o: { id: looks.trim() }, label: t.inIt(looks.trim()) }] : [])];
  });
  function takes(is) {
    if (!is.o) return shows(is.of.id);
    close();
    is.of.take(is.o.id);
  }
  const enters = (e) => { if (e.key === 'Enter' && !e.isComposing && e.target.type === 'search' && found[0]) { e.preventDefault(); takes(found[0]); } };
  /** The arrow keys go through the list, as in a menu. */
  function steps(e) {
    const by = { ArrowDown: 1, ArrowUp: -1 }[e.key];
    if (!by) return;
    const all = [...e.currentTarget.querySelectorAll('input, a, button')], next = all[all.indexOf(document.activeElement) + by];
    if (next) { e.preventDefault(); next.focus(); }
  }
  /** What opens takes the keyboard. A phone would put its own over the list. */
  const lands = (node) => { if (node.closest('dialog')?.open) (phone ? node : node.querySelector('input') ?? node.querySelector('.list :is(a, button)') ?? node).focus(); };
</script>

{#snippet aProject(name, stars = false)}
  {@const is = starred(project.all).includes(name)}
  <li>
    <a href={leadsTo(name)} aria-current={name === now ? 'true' : undefined} aria-label={inWords(name)}><ProjectMark {name} /><span>{projectName(name)}</span><Badge count={waitsIn(name)} /></a>
    {#if stars && several}<button type="button" class="star" class:is aria-pressed={is} aria-label={f.star(projectName(name))} title={(is ? f.unstar : f.star)(projectName(name))} onclick={() => star(name, !is, project.all)}><Icon name={is ? 'starred' : 'star'} size={20} /></button>{/if}
  </li>
{/snippet}
{#snippet option(of, o)}
  <li><button type="button" title={o.title} aria-pressed={o.id === of.value} onclick={() => takes({ of, o })}><span>{o.label}</span>{#if o.count !== undefined}<small>{say(o.count)}</small>{/if}{#if o.id === of.value}<Icon name="check" size={18} />{/if}</button></li>
{/snippet}

<div class="filter" class:phone role="group" aria-label={t.name} bind:clientWidth={room} data-testid="filter">
  <Icon name="filter" size={18} />
  {#each inBar as is (is.id)}
    <span class="token" data-kind={is.id}>
      <button type="button" class="value" aria-haspopup="dialog" aria-expanded={open === is.id} aria-label={is.id === PROJECT ? inWords(is.value) : undefined} onclick={(e) => show(e, is.id)}>
        {#if is.id === PROJECT}<ProjectMark name={is.value} />{:else if !is.word && !phone}<small>{is.label}</small>{/if}<span>{is.says}</span>{#if is.id === PROJECT}<Badge count={waitsIn(is.value)} />{/if}
      </button>
      {#if canGo(is)}<button type="button" class="out" aria-label={t.out(is.says)} title={t.out(is.says)} onclick={() => is.take(is.usual)}><Icon name="close" size={14} /></button>{/if}
    </span>
  {/each}
  <button type="button" class="by" aria-haspopup="dialog" aria-expanded={open === 'all'} onclick={(e) => show(e, 'all')} data-testid="filter-by">
    {#if !chosen.length}<b>{several || !project.now ? t.every : projectName(project.now)}</b>{/if}
    {#if chosen.length > inBar.length}<b class="rest">+{chosen.length - inBar.length}</b>{/if}
    <span class:unseen={phone}>{chosen.length ? t.more : t.by(kinds.map((is) => is.label))}</span>
    <Icon name="down" size={16} />
  </button>
</div>

{#if open}
  <Popover label={t.name} {at} onclose={close} data-testid="filter-list">
    {#key open}
      <!-- svelte-ignore a11y_no_static_element_interactions, a11y_autofocus -->
      <div class="in" tabindex="-1" autofocus={phone} onkeydown={(e) => { enters(e); steps(e); }} {@attach lands}>
        {#if kind}<div class="head"><Button quiet sign="back" label={t.back} onclick={() => shows('all')} /><h2>{kind.label}</h2></div>{/if}
        {#if kind?.word}
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <div class="find" onkeydown={(e) => { if (e.key === 'Enter' && !e.isComposing) { e.preventDefault(); close(); } }}><Find label={kind.label} value={kind.value} onfind={(text) => kind.take(text)} /></div>
        {:else if !kind || kind.options.length > MANY}<div class="find"><Find wait={0} label={kind ? t.findIn(kind.label) : t.find} value={looks} onfind={(text) => (looks = text)} /></div>{/if}

        {#if looks}
          {#if found.length}
            <ul class="list" role="list">
              {#each found as is, i (i)}
                {#if is.of.id === PROJECT && is.o}{@render aProject(is.o.id, !!kind)}
                {:else}<li><button type="button" onclick={() => takes(is)}><span>{is.label}</span>{#if is.o && is.of.options?.length && !kind}<small>{is.of.label}</small>{/if}</button></li>{/if}
              {/each}
            </ul>
          {:else}<Empty title={t.none} />{/if}
        {:else if kind?.id === PROJECT}
          <ul class="list" role="list">
            {#if several}<li><a href={leadsTo('')} aria-current={now ? undefined : 'true'}><Icon name="project" size={20} /><span>{f.allMyWork}</span></a></li>{/if}
            {#each project.all as name (name)}{@render aProject(name, true)}{/each}
          </ul>
          <ul class="list below" role="list">
            {#if several}<li><a href={to('waits', '', '', { project: '' })}><Icon name="reload" size={20} /><span>{f.waits}</span></a></li>{/if}
            <li><a href={to('projects')}><Icon name="project" size={20} /><span>{f.allProjects}</span></a></li>
            <li><button type="button" onclick={() => { close(); newWork(); }}><Icon name="plus" size={20} /><span>{f.newWork}</span></button></li>
          </ul>
        {:else if kind && !kind.word}<ul class="list" role="list">{#each kind.options as o (o.id)}{@render option(kind, o)}{/each}</ul>
        {:else if !kind}
          {#if several && first.length}
            <h3>{last.length ? t.lastUsed : f.projects}</h3>
            <ul class="list" role="list">{#each first as name (name)}{@render aProject(name)}{/each}</ul>
          {/if}
          <h3>{t.filterBy}</h3>
          <ul class="list" role="list">
            {#each kinds as is (is.id)}<li><button type="button" data-kind={is.id} onclick={() => shows(is.id)}><span>{is.word ? t.word : is.label}</span><small>{is.says}</small><Icon name="next" size={16} /></button></li>{/each}
          </ul>
          {#each orders as order (order.id)}
            <h3>{t.order}</h3>
            <ul class="list" role="list">{#each order.options as o (o.id)}{@render option(order, o)}{/each}</ul>
          {/each}
          {#if canClear}<ul class="list below" role="list"><li><button type="button" onclick={clear}><Icon name="close" size={16} /><span>{t.clear}</span></button></li></ul>{/if}
        {/if}
      </div>
    {/key}
  </Popover>
{/if}

<style>
  /* The bar is as high as a finger needs; what stands in it is as high as what points at it: --size-hand. */
  .filter { flex: 0 1 760px; min-width: 0; display: flex; align-items: center; gap: 6px; box-sizing: border-box; height: var(--size-tap); padding-inline: 14px 5px; border-radius: var(--round); background: var(--tint); }
  .filter.phone { flex: 1; padding-inline: 10px 0; }
  .filter > :global(.icon) { flex: none; color: var(--soft); }
  button { display: inline-flex; align-items: center; box-sizing: border-box; min-width: 0; min-height: var(--size-hand); padding: 0; border: 0; border-radius: var(--round-s); background: none; color: var(--ink); font: inherit; cursor: pointer; }
  .token { flex: 0 1 auto; min-width: 0; max-width: 15rem; display: inline-flex; box-sizing: border-box; height: var(--size-hand); border-radius: var(--round-s); background: var(--ground) padding-box; box-shadow: 0 1px 3px rgb(0 0 0 / 0.12); }
  .phone .token { border-block: 5px solid transparent; box-shadow: none; }
  .phone .token button { margin-block: -5px; }
  .value { gap: var(--s2); padding-inline: 10px 2px; font-weight: var(--w-strong); }
  .value:last-child { padding-inline-end: 10px; }
  .value small { flex: none; color: var(--soft); font-size: var(--small); font-weight: var(--w-text); }
  .value > span, .by > * { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .value > :global(.badge), .by > :global(.icon) { flex: none; }
  .out { flex: none; justify-content: center; width: var(--size-hand); }
  .by { flex: 1; gap: var(--s2); padding-inline: 10px; text-align: start; }
  .phone .by { min-width: var(--size-tap); justify-content: flex-end; }
  .phone .by > b { margin-inline-end: auto; }
  .by b { flex: 0 1 auto; font-weight: var(--w-strong); }
  .by:has(.rest) { flex: 1 0 auto; }
  .by .rest { flex: none; }
  .by > span { flex: 0 10 auto; color: var(--soft); }
  .by > :global(.icon) { margin-inline-start: auto; }
  .phone .by > :global(.icon) { margin-inline-start: 0; }
  .by > .unseen { position: absolute; width: 1px; height: 1px; clip-path: inset(50%); }
  @media (hover: hover) { :is(.out, .by, .list button, .list a):hover { background: color-mix(in srgb, var(--ink) 6%, transparent); } }

  .in { outline: 0; }
  .head { display: flex; align-items: center; gap: var(--s1); }
  h2 { font-size: var(--name); font-weight: var(--w-strong); }
  h3 { margin: 0; padding: var(--s3) 10px var(--s1); color: var(--soft); font-size: var(--small); font-weight: var(--w-text); }
  .find { padding: var(--s1) var(--s1) var(--s2); }
  .list { margin: 0; padding: 0; list-style: none; }
  .list.below { margin-top: var(--s1); padding-top: var(--s1); border-top: 1px solid var(--line); }
  .list li { display: flex; align-items: center; }
  .list :is(a, button:not(.star)) { flex: 1; min-width: 0; display: flex; align-items: center; gap: var(--s3); box-sizing: border-box; min-height: var(--size-tap); padding: 6px 10px; border-radius: var(--round); color: var(--ink); text-align: start; text-decoration: none; }
  .list span { min-width: 0; overflow-wrap: anywhere; }
  .list small { min-width: 0; margin-inline-start: auto; overflow: hidden; color: var(--soft); font-size: var(--small); text-overflow: ellipsis; white-space: nowrap; }
  .list button > :global(.icon:last-child:not(:only-child)) { color: var(--soft); }
  .list button > span + :global(.icon) { margin-inline-start: auto; }
  .list :is([aria-current], [aria-pressed='true']:not(.star)) { font-weight: var(--w-strong); background: var(--tint); }
  .star { flex: none; justify-content: center; width: var(--size-tap); min-height: var(--size-tap); color: var(--soft); }
  .star.is { color: var(--ink); }
</style>
