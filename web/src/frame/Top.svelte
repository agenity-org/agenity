<!--
  Top: what stands above every page (docs/adr/0064). At the left of which work the page speaks: all of it, one of the projects that this person
  keeps at the top, or another one behind "More projects". At the right what is new, and the person's own pages behind their picture.

    bare      Agenity is being set up: there is no project yet
-->
<script>
  import { untrack } from 'svelte';
  import Icon from '../components/Icon.svelte';
  import Bell from '../components/inbox/Bell.svelte';
  import Badge from '../parts/Badge.svelte';
  import Empty from '../parts/Empty.svelte';
  import Find from '../parts/Find.svelte';
  import Face from '../parts/Face.svelte';
  import Popover from '../parts/Popover.svelte';
  import ProjectMark from '../parts/ProjectMark.svelte';
  import { PLACES } from '../lib/address.js';
  import { inbox } from '../lib/chats.svelte.js';
  import { here, to } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { loadMe, star, starred } from '../lib/me.svelte.js';
  import { several, tellsApart } from '../lib/people.svelte.js';
  import { project, projectName } from '../lib/project.svelte.js';
  import { size } from '../lib/size.svelte.js';
  import { askGate, who } from '../lib/who.svelte.js';
  import { w } from '../words/index.js';
  import { newWork } from './does.svelte.js';
  import OwnPages from './OwnPages.svelte';

  let { bare = false } = $props();
  const f = w.frame, ORGANIZATION = ['people', 'connectors', 'places', 'records'];
  const page = $derived(PLACES[here.under.place]), one = $derived(!!page.one);
  const now = $derived(one ? project.now : here.project);
  // The four pages of the organization and the person's own ones are about no project, but for who is in one.
  const members = $derived(here.under.place === 'people' && here.under.what !== 'roles' && several());
  const ofAll = $derived(members ? '' : ORGANIZATION.includes(here.under.place) ? f.organization : here.under.place === 'me' ? f.me : '');

  let wide = $state(0), open = $state(''), at = $state.raw(null), looks = $state('');
  const room = $derived(Math.max(1, Math.floor((wide - 330) / 170))); // so many names have room beside the two buttons
  const shown = $derived.by(() => {
    const kept = starred(project.all), first = kept.slice(0, room);
    return !now || first.includes(now) || !project.all.includes(now) ? first : [...kept.filter((n) => n !== now).slice(0, room - 1), now];
  });
  const found = $derived(project.all.filter((name) => !looks || `${name} ${projectName(name)}`.toLowerCase().includes(looks.toLowerCase())));
  const waitsIn = (name) => inbox().projects[name] ?? 0;

  /** The same page for another project. Where a page is about one project only, all of them are at Home. */
  function leadsTo(name) {
    const { place, what } = here.under;
    if (ofAll || (!name && one)) return to('home', '', '', { project: name });
    if (place === 'agent') return to('team', '', '', { project: name });
    return to(place, page.tabs ? what : '', '', { project: name });
  }
  function show(e, which, end = false) {
    const r = e.currentTarget.getBoundingClientRect();
    at = { x: end ? r.right : r.left, y: r.bottom + 6 };
    open = which;
    looks = '';
  }
  const close = () => { open = ''; };
  $effect(() => { loadMe(); });
  // A list that hangs here belongs to the page below it: with the way back of the browser, or a link elsewhere, it goes.
  $effect(() => { void [here.place, here.what, here.part, here.project]; untrack(close); });
  // Once for each person that a gate lets in, and not with each news of who else is here.
  const gate = $derived(live.gate && !tellsApart() ? live.gate : '');
  $effect(() => { if (gate) untrack(askGate); });
  const inWords = (name) => (waitsIn(name) ? f.waitsIn(projectName(name), waitsIn(name)) : undefined);
</script>

<header class="top" class:phone={!size.rail} bind:clientWidth={wide}>
  {#if bare}<b class="of">{f.agenity}</b>
  {:else if !size.rail}
    <button class="which" type="button" aria-haspopup="dialog" aria-expanded={open === 'projects'} onclick={(e) => show(e, 'projects')} data-testid="more-projects">
      {#if ofAll}<span>{ofAll}</span>{:else if now}<ProjectMark name={now} /><span>{projectName(now)}</span>{:else}<span>{f.allMyWork}</span>{/if}<Icon name="down" size={18} />
    </button>
  {:else}
    {#if ofAll}<b class="of">{ofAll}</b>
    {:else if project.all.length > 1}
      <nav class="group" aria-label={f.whatIsShown} data-testid="top-projects">
        <a href={leadsTo('')} aria-current={now ? undefined : 'true'}>{f.all}</a>
        {#each shown as name (name)}<a href={leadsTo(name)} aria-current={name === now ? 'true' : undefined} aria-label={inWords(name)}><ProjectMark {name} /><span>{projectName(name)}</span><Badge count={waitsIn(name)} /></a>{/each}
      </nav>
    {:else if now}<b class="of">{projectName(now)}</b>{/if}
    <button class="which" type="button" aria-haspopup="dialog" aria-expanded={open === 'projects'} onclick={(e) => show(e, 'projects')} data-testid="more-projects"><span>{project.all.length > 1 && !ofAll ? f.moreProjects : f.projects}</span><Icon name="down" size={18} /></button>
  {/if}

  <div class="mine">
    {#if !bare}<button class="bell" type="button" aria-label={f.bell(inbox().bell)} title={f.bell(inbox().bell)} aria-haspopup="dialog" aria-expanded={open === 'bell'} onclick={(e) => show(e, 'bell', true)} data-testid="bell"><Icon name="bell" size={23} /><span class="count"><Badge count={inbox().bell} /></span></button>{/if}
    <button class="me" type="button" aria-label={f.mePicture(who()?.name)} title={f.mePicture(who()?.name)} aria-haspopup="dialog" aria-expanded={open === 'me'} onclick={(e) => show(e, 'me', true)} data-testid="me"><Face person name={who()?.name ?? ''} letters={who()?.letters ?? ''} size={36} /></button>
  </div>
</header>

{#if open === 'projects'}
  <Popover label={f.projects} {at} onclose={close} data-testid="projects-list">
    {#if project.all.length > 8}<div class="find"><Find label={f.findProject} value={looks} onfind={(text) => (looks = text)} /></div>{/if}
    {#if !found.length && looks}<Empty title={f.noSuchProject} />{/if}
    <ul class="list">
      {#if project.all.length > 1 && !looks}<li><a href={leadsTo('')} aria-current={now || ofAll ? undefined : 'true'}><Icon name="project" size={20} /><span>{f.allMyWork}</span></a></li>{/if}
      {#each found as name (name)}{@const is = starred(project.all).includes(name)}
        <li>
          <a href={leadsTo(name)} aria-current={name === now ? 'true' : undefined} aria-label={inWords(name)}><ProjectMark {name} /><span>{projectName(name)}</span><Badge count={waitsIn(name)} /></a>
          {#if project.all.length > 1}<button type="button" class:is aria-pressed={is} aria-label={f.star(projectName(name))} title={(is ? f.unstar : f.star)(projectName(name))} onclick={() => star(name, !is, project.all)}><Icon name={is ? 'starred' : 'star'} size={20} /></button>{/if}
        </li>
      {/each}
    </ul>
    <ul class="list below">
      {#if project.all.length > 1}<li><a href={to('waits', '', '', { project: '' })}><Icon name="reload" size={20} /><span>{f.waits}</span></a></li>{/if}
      <li><a href={to('projects')}><Icon name="project" size={20} /><span>{f.allProjects}</span></a></li>
      <li><button type="button" class="new" onclick={() => { close(); newWork(); }}><Icon name="plus" size={20} /><span>{f.newWork}</span></button></li>
    </ul>
  </Popover>
{:else if open === 'bell'}
  <Popover label={f.inInbox(inbox().open)} {at} end onclose={close} data-testid="bell-list"><Bell /></Popover>
{:else if open === 'me'}
  <Popover label={f.me} {at} end onclose={close} data-testid="own-pages">
    {#if who()}<div class="says"><h2>{who().name}</h2>{#if who().address && !who().name.includes(who().address)}<p>{who().address}</p>{/if}</div>{/if}
    <OwnPages onclose={close} />
  </Popover>
{/if}

<style>
  .top { flex: 0 0 auto; display: flex; align-items: center; gap: var(--s2); box-sizing: border-box; min-height: 65px; padding: 7px var(--side); border-bottom: 1px solid var(--line); background: var(--ground); }
  .top.phone { min-height: 56px; padding-block: 6px; }
  button { display: inline-flex; align-items: center; justify-content: center; box-sizing: border-box; min-width: var(--size-tap); min-height: var(--size-tap); padding: 0; border: 0; border-radius: var(--round); background: none; color: var(--ink); font: inherit; cursor: pointer; }
  .group { display: flex; min-width: 0; padding: 3px; border-radius: calc(var(--round) + 3px); background: var(--tint); }
  .group a { display: inline-flex; align-items: center; gap: var(--s2); box-sizing: border-box; min-width: var(--size-tap); max-width: 13rem; min-height: var(--size-tap); padding: 0 14px; border-radius: var(--round); color: var(--ink); text-decoration: none; }
  .group a[aria-current] { background: var(--ground); font-weight: var(--w-strong); box-shadow: 0 1px 3px rgb(0 0 0 / 0.12); }
  .group a:first-child { justify-content: center; }
  :is(.group a, .which) span:not(.count) { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .which { flex: 0 1 auto; min-width: 0; gap: var(--s2); padding: 0 12px; font-weight: var(--w-strong); }
  .phone .which { padding-inline: 4px; font-size: var(--name); }
  .which > :global(svg) { flex: none; }
  .of { min-width: 0; font-weight: var(--w-strong); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .mine { flex: 0 0 auto; display: flex; align-items: center; gap: var(--s1); margin-inline-start: auto; }
  .bell { position: relative; }
  .bell .count { position: absolute; top: 1px; inset-inline-start: calc(50% + 2px); }
  .me { border-radius: 50%; }
  @media (hover: hover) { :is(.which, .bell):hover { background: var(--tint); } }

  .says { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 var(--s3); padding: var(--s1) var(--s2) var(--s2); }
  .says h2 { font-size: var(--name); overflow-wrap: anywhere; min-width: 0; }
  .says p { flex: 1 0 100%; color: var(--soft); font-size: var(--small); overflow-wrap: anywhere; }
  .says a { display: inline-flex; align-items: center; min-height: var(--size-tap); color: var(--ink); text-underline-offset: 3px; }
  .find { padding: var(--s1) var(--s1) var(--s2); }
  .list { margin: 0; padding: 0; list-style: none; }
  .list.below { margin-top: var(--s1); padding-top: var(--s1); border-top: 1px solid var(--line); }
  .list li { display: flex; align-items: center; }
  .list :is(a, .new) { flex: 1; min-width: 0; display: flex; align-items: center; justify-content: flex-start; gap: var(--s3); box-sizing: border-box; min-height: var(--size-tap); padding: 6px 10px; border-radius: var(--round); color: var(--ink); text-align: start; text-decoration: none; }
  .list :is(a, .new) > span:not(.count) { min-width: 0; overflow-wrap: anywhere; }
  .list a[aria-current] { font-weight: var(--w-strong); background: var(--tint); }
  .list li > button:not(.new) { flex: none; color: var(--soft); }
  .list li > button.is { color: var(--ink); }
  @media (hover: hover) { .list :is(a, button):hover { background: var(--tint); } }
</style>
