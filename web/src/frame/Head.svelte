<!--
  Head: the name of a place, for which project it is, and the one or two things that are done there. On a page without the list of names at
  the left it also holds the sign that leads to More.

    title      the name; as a snippet `name` where more than words belong there
    about      it is about one project: with several of them the person can choose another one here
    all        with about: "All projects" is one of the choices
    back       { to, name }: where one came from
    sun        it stands on the head of a page that is on the sun
    actions
-->
<script>
  import Icon from '../components/Icon.svelte';
  import { here, to } from '../lib/here.svelte.js';
  import { choose, project } from '../lib/project.svelte.js';
  import { size } from '../lib/size.svelte.js';
  import { w } from '../words/index.js';

  let { title, name = undefined, about = false, all = false, back = undefined, sun = false, actions } = $props();
  const now = $derived(all ? here.project : project.now);
  const more = $derived(!size.rail && !['more', 'settings'].includes(here.under.place));
</script>

<header class="head" class:holds={more} data-on={sun ? 'sun' : undefined}>
  {#if back}<a class="back" href={back.to}><Icon name="back" size={20} /><span>{back.name}</span></a>{/if}
  {#if name}{@render name()}{:else}<h1>{title}</h1>{/if}
  {#if about && project.all.length > 1}
    <label class="project"><select aria-label={w.frame.project} value={now} onchange={(e) => choose(e.currentTarget.value)}>
      {#if all}<option value="">{w.frame.allProjects}</option>{/if}
      {#each project.all as p (p)}<option value={p}>{p}</option>{/each}
    </select><Icon name="down" size={18} /></label>
  {:else if about && now}<span class="only">{now}</span>{/if}
  {#if actions}<div class="actions">{@render actions()}</div>{/if}
  {#if more}<a class="more" href={to('more')} aria-label={w.frame.more} title={w.frame.more}><Icon name="menu" size={24} /></a>{/if}
</header>

<style>
  .head { position: relative; flex: 0 0 auto; display: flex; flex-wrap: wrap; align-items: center; gap: var(--s1) var(--s3); min-height: 60px; box-sizing: border-box; padding: var(--s2) var(--side) var(--s2); background: var(--ground); color: var(--ink); }
  h1 { min-width: 0; margin: 0; font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); overflow-wrap: anywhere; }
  .back { flex: 0 0 auto; display: inline-flex; align-items: center; gap: 2px; min-height: var(--size-tap); margin-inline-start: -6px; padding-inline-end: var(--s2); color: var(--ink); font-weight: var(--w-strong); text-decoration: none; }
  @media (hover: hover) { .back:hover span { text-decoration: underline; text-underline-offset: 3px; } }
  .project { position: relative; display: inline-flex; align-items: center; min-width: 0; max-width: min(18rem, 60vw); }
  .project :global(.icon) { position: absolute; inset-inline-end: 10px; pointer-events: none; }
  select { appearance: none; min-width: 0; max-width: 100%; min-height: var(--size-tap); padding: 0 34px 0 12px; border: 1px solid var(--edge); border-radius: 0; background: transparent; color: var(--ink); font: inherit; font-weight: var(--w-strong); text-overflow: ellipsis; cursor: pointer; }
  select option { background: var(--ground); color: var(--ink); }
  .only { color: var(--soft); overflow-wrap: anywhere; }
  .actions { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); margin-inline-start: auto; }
  /* It keeps its corner, also where the actions need a line of their own. */
  .holds { padding-inline-end: calc(var(--side) + 38px); }
  .more { position: absolute; inset-block-start: var(--s2); inset-inline-end: calc(var(--side) - 10px); display: grid; place-items: center; width: var(--size-tap); height: var(--size-tap); color: var(--ink); }
  @media (max-width: 719px) { .actions { margin-inline-start: 0; } .project + .actions, h1 + .actions { margin-inline-start: auto; } }
</style>
