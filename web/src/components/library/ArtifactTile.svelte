<!--
  ArtifactTile: one thing that an agent made, small: how it looks, its name, who made it and when. The whole tile opens it.

    a         of GET /api/v1/artifacts
    href      where it opens
    project   its project, '' where the page says it already
-->
<script>
  import ProjectMark from '../../parts/ProjectMark.svelte';
  import { left, maker, returns } from '../../lib/artifacts.svelte.js';
  import { when } from '../../lib/library.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { lang, w } from '../../words/index.js';
  import Glance from './Glance.svelte';
  let { a, href, project = '' } = $props();
  const t = w.artifacts, waits = $derived(a.asked && !a.stays);
  const says = $derived(waits ? t.waits : a.wants?.by ? t.wanted(a.wants.by) : '');
</script>

<a class="tile" {href} data-artifact={a.id} onclick={() => left(a.id)} {@attach returns(a.id)}>
  <span class="look"><Glance {a} /></span>
  <span class="words"><b>{a.title}</b><small>{t.by(a.kind, maker(a), a.version)}</small></span>
  {#if says}<span class="says">{says}</span>{/if}
  <span class="foot">{#if project}<ProjectMark name={project} /><span class="project">{projectName(project)}</span>{/if}<time datetime={a.changed}>{when(a.changed, Date.now(), lang)}</time></span>
</a>

<style>
  .tile { box-sizing: border-box; display: flex; flex-direction: column; gap: var(--s2); min-width: 0; padding: var(--s2) var(--s2) var(--s3); border: 1px solid var(--line); border-radius: var(--round); background: var(--ground); color: var(--ink); text-decoration: none; }
  @media (hover: hover) { .tile:hover { border-color: var(--edge); } .tile:hover b { text-decoration: underline; text-underline-offset: 3px; } }
  .look { position: relative; display: block; height: 9rem; border-radius: var(--round-s); background: var(--tint); overflow: hidden; }
  .words { display: grid; gap: 2px; padding-inline: var(--s1); overflow-wrap: anywhere; }
  b { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 3; line-clamp: 3; overflow: hidden; font-weight: var(--w-strong); line-height: 1.3; }
  small { font-size: var(--small); color: var(--soft); }
  .says { align-self: start; margin-inline: var(--s1); padding: 2px var(--s2); border-radius: var(--round-full); background: var(--sun-wash); font-size: var(--small); font-weight: var(--w-strong); }
  .foot { display: flex; align-items: center; gap: var(--s2); margin-top: auto; padding-inline: var(--s1); font-size: var(--small); color: var(--soft); }
  .project { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  time { margin-inline-start: auto; white-space: nowrap; }
  .foot > time:first-child { margin-inline-start: 0; }
</style>
