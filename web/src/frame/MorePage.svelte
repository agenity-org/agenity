<!-- MorePage: on a phone all that has no name in the bar, in one list: the Library, the projects, the organization, and the person's own pages.
     The terminals are one tap away in Team, and not here too. -->
<script>
  import Icon from '../components/Icon.svelte';
  import Page from '../parts/Page.svelte';
  import { to } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { project } from '../lib/project.svelte.js';
  import { w } from '../words/index.js';
  import { newWork } from './does.svelte.js';
  import OwnPages from './OwnPages.svelte';
  const f = w.frame;
  const WORK = $derived([['library', 'library', f.library], ['projects', 'project', f.projects], ...(project.all.length > 1 ? [['waits', 'reload', f.waits]] : []), ['room', 'room', f.room]]);
  const ORGANIZATION = [['people', 'person', f.people], ['connectors', 'plug', f.connectors], ['places', 'cluster', f.places], ['rules', 'settings', f.rules], ['records', 'records', f.records]];
</script>

{#snippet list(of)}<ul>{#each of as [id, icon, name] (id)}<li><a href={to(id)}><Icon name={icon} size={22} /><span>{name}</span><Icon name="next" size={16} /></a></li>{/each}</ul>{/snippet}

<Page title={f.more} narrow data-testid="more">
  <button type="button" class="new" onclick={newWork}><Icon name="plus" size={22} /><span>{f.newWork}</span></button>
  {@render list(WORK)}
  <h2>{f.organization}</h2>
  {@render list(ORGANIZATION)}
  <h2>{f.me}</h2>
  <OwnPages />
  {#if live.version}<p>{f.version(live.version)}</p>{/if}
</Page>

<style>
  ul { margin: 0; padding: 0; list-style: none; }
  h2 { margin: var(--s4) 10px var(--s1); font-size: var(--small); font-weight: var(--w-strong); color: var(--soft); }
  :is(a, .new) { width: 100%; box-sizing: border-box; display: flex; align-items: center; gap: var(--s3); min-height: 50px; padding: 4px 10px; border: 0; background: none; color: var(--ink); font: inherit; text-align: start; text-decoration: none; cursor: pointer; }
  a > :global(svg:last-child) { margin-inline-start: auto; color: var(--soft); }
  p { padding: var(--s3) 10px; color: var(--soft); font-size: var(--small); overflow-wrap: anywhere; }
</style>
