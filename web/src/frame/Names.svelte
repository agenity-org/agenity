<!--
  Names: where one can go. At the left on a wide page; a bar of five below on a phone, with the conversation in its middle. Each is a link,
  so it can be opened beside. The bar of a phone leads to where one was in Talk and in Team, and a second tap to the beginning of it.

    phone     it is the bar
    talk      the conversation has a name here: it does not stand beside the page
    forYou    how many things wait for this person; only Home says it
    fresh     there is something to read in a conversation
    calls     an agent goes on only when this person does something, such as sign in again: Team says it in red
    bare      Agenity is being set up: there is nowhere to go yet
-->
<script>
  import Icon from '../components/Icon.svelte';
  import Badge from '../parts/Badge.svelte';
  import { here, plain, to } from '../lib/here.svelte.js';
  import { choose, project, projectName } from '../lib/project.svelte.js';
  import { w } from '../words/index.js';
  import { newWork } from './does.svelte.js';
  import { lastAgent } from './last.svelte.js';
  import { lastTalk } from './leads.svelte.js';

  let { phone = false, talk = false, forYou = 0, fresh = false, calls = false, bare = false } = $props();
  const f = w.frame, MOST = 5; // names of projects in the list

  const again = $derived({ talk: here.lit === 'talk', team: here.lit === 'team' });
  const places = $derived([
    { id: 'home', icon: 'home', to: to('home') },
    ...(phone ? [] : [{ id: 'state', icon: 'state', to: to('state') }]),
    { id: 'board', icon: 'board', to: to('board') },
    ...(phone ? [{ id: 'talk', icon: 'wave', to: again.talk ? to('talk') : to('talk', lastTalk()) }] : []),
    { id: 'team', icon: 'agents', to: phone && !again.team && lastAgent() ? to('agent', lastAgent()) : to('team') },
    { id: 'library', icon: 'library', to: to('library') },
    // At the left it comes last: the five stay where they are when it comes and goes.
    ...(!phone && (talk || here.lit === 'talk') ? [{ id: 'talk', icon: 'chat', to: to('talk') }] : []),
  ]);
  // Its address differs behind the "?", and to follow that as a link would load the page again.
  function toProject(e, name) { if (plain(e)) { e.preventDefault(); choose(name); } }
  const ofProject = (name) => { const url = new URL(location.href); url.searchParams.set('project', name); return url.search + (location.hash || '#/'); };
</script>

{#snippet place(p)}
  <a href={p.to} class:talk={phone && p.id === 'talk'} aria-current={here.lit === p.id ? 'page' : undefined}>
    <i class="sign"><Icon name={p.icon} size={24} /></i>
    <span>{f[p.id]}</span>
    {#if p.id === 'home'}<span class="count"><Badge count={forYou} /></span>{/if}
    {#if p.id === 'talk' && fresh}<b class="fresh" role="img" aria-label={f.fresh}></b>{/if}
    {#if p.id === 'team' && calls}<b class="fresh calls" role="img" aria-label={f.calls}></b>{/if}
  </a>
{/snippet}

{#if phone}
  <nav class="bar" aria-label={f.agenity}>{#if !bare}{#each places as p (p.id)}{@render place(p)}{/each}{:else}<a href={to('more')}><i class="sign"><Icon name="menu" size={24} /></i><span>{f.more}</span></a>{/if}</nav>
{:else}
  <nav class="rail" aria-label={f.agenity}>
    <a class="brand" href={to('home')}>{f.agenity}</a>
    {#if !bare}
      {#each places as p (p.id)}{@render place(p)}{/each}
      <hr />
      {#if project.all.length > 1}
        <div class="projects" role="group" aria-label={f.projects}>
          {#each project.all.slice(0, MOST) as name (name)}
            <a href={ofProject(name)} aria-current={here.project === name ? 'true' : undefined} onclick={(e) => toProject(e, name)}><i class="sign"><Icon name="project" size={20} /></i><span>{projectName(name)}</span></a>
          {/each}
        </div>
      {/if}
      <button type="button" onclick={newWork}><i class="sign"><Icon name="plus" size={24} /></i><span>{f.newWork}</span></button>
      <a href={to('projects')} aria-current={here.lit === 'projects' ? 'page' : undefined}><i class="sign"><Icon name="project" size={24} /></i><span>{project.all.length > MOST ? f.allProjects : f.projects}</span></a>
    {/if}
    <a href={to('more')} aria-current={here.lit === 'more' ? 'page' : undefined}><i class="sign"><Icon name="menu" size={24} /></i><span>{f.more}</span></a>
  </nav>
{/if}

<style>
  a, button { color: var(--ink); text-decoration: none; }
  .sign { display: grid; place-items: center; font-style: normal; }
  .fresh { width: 10px; height: 10px; border-radius: 50%; background: var(--ink); }

  .rail { flex: 0 0 auto; width: var(--size-rail); box-sizing: border-box; display: flex; flex-direction: column; gap: 2px; padding: var(--s4) var(--s3); border-inline-end: 1px solid var(--line); overflow-y: auto; }
  .rail :is(a, button) { flex: 0 0 auto; box-sizing: border-box; display: flex; align-items: center; gap: var(--s3); width: 100%; min-height: var(--size-tap); padding: 6px 10px; border: 0; background: none; font: inherit; line-height: 1.2; text-align: start; cursor: pointer; }
  .rail :is(a, button) > span:not(.count) { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .rail .brand { min-height: 36px; padding-bottom: var(--s3); font-size: 1.375rem; font-weight: var(--w-head); }
  .rail .count { margin-inline-start: auto; }
  .rail .fresh { flex: 0 0 auto; margin-inline-start: auto; }
  .rail [aria-current='page'] { background: var(--sun); color: var(--on-sun); font-weight: var(--w-strong); }
  .rail [aria-current='page'] .fresh { background: var(--on-sun); }
  .fresh.calls, .rail [aria-current='page'] .fresh.calls { background: var(--badge); }
  .rail [aria-current='true'] { font-weight: var(--w-strong); }
  .rail [aria-current='true'] span { text-decoration: underline; text-decoration-thickness: 2px; text-underline-offset: 5px; }
  .rail .projects { display: contents; }
  .rail .projects .sign { width: 24px; }
  @media (hover: hover) { .rail :is(a, button):not([aria-current='page'], .brand):hover { background: var(--tint); } }
  hr { flex: 0 0 auto; width: 100%; margin: 10px 0; border: 0; border-top: 1px solid var(--line); }

  .bar { flex: 0 0 auto; display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); border-top: 1px solid var(--line); padding-bottom: env(safe-area-inset-bottom, 0); background: var(--ground); }
  .bar a { position: relative; box-sizing: border-box; display: grid; justify-items: center; align-content: start; gap: 2px; min-height: 58px; padding: 8px 0; color: var(--soft); font-size: var(--tiny); }
  .bar [aria-current] { color: var(--ink); font-weight: var(--w-strong); }
  .bar .count { position: absolute; top: 3px; inset-inline-start: calc(50% + 8px); }
  .bar .fresh { position: absolute; top: 2px; inset-inline-start: calc(50% + 20px); box-shadow: 0 0 0 2px var(--ground); }
  .bar .calls { inset-inline-start: calc(50% + 10px); }
  .bar .talk { color: var(--ink); }
  .bar .talk .sign { width: 50px; height: 36px; margin-top: -4px; border-radius: 18px; background: var(--sun); color: var(--on-sun); }
</style>
