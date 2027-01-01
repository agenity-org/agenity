<!--
  LibraryPage: what agents make, and what is known (docs/adr/0068). At the right one says whose it is: one's own, that of the projects, or the
  organization's. Below stand the parts that this level has. What was asked, what stands in the middle of the map and which source lies open are in the
  address (`map`, `document`, `own`), so an answer can be sent and gone back to.
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Page from '../../parts/Page.svelte';
  import Pick from '../../parts/Pick.svelte';
  import Tabs from '../../parts/Tabs.svelte';
  import { LEVELS, PARTS, usual } from '../../lib/artifacts.svelte.js';
  import { away, go, here, open, to } from '../../lib/here.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { choose, project as now, projectName } from '../../lib/project.svelte.js';
  import { w } from '../../words/index.js';
  import Artifact from './Artifact.svelte';
  import Artifacts from './Artifacts.svelte';
  import Code from './Code.svelte';
  import Lessons from './Lessons.svelte';
  import MapPage from './MapPage.svelte';
  import Mine from './Mine.svelte';
  let { project = '', tab = 'artifacts', id = '', onopen = () => {}, onwork = () => {} } = $props();
  const f = w.frame, t = w.artifacts;

  const map = $derived(here.under.place === 'map');
  const part = $derived(!map ? tab : !here.under.what && here.under.part ? 'relations' : 'files'); // the answer stands with the files, the map alone is the relations
  const asked = $derived(here.asks.of);
  const level = $derived(!map && Object.hasOwn(LEVELS, asked) ? asked : map ? 'project' : usual(part));
  const is = $derived(PARTS[level].includes(part) ? part : 'artifacts');
  /** An address says whose it is only where that is not what everybody expects. */
  const at = (l, p) => to('library', p, '', { of: l === usual(p) ? '' : l });
  const parts = $derived(PARTS[level].map((p) => ({ id: p, label: t.tabs[p], href: at(level, p) })));
  const levels = $derived(Object.keys(LEVELS).map((l) => ({ id: l, label: t.level[l], href: at(l, PARTS[l].includes(is) ? is : 'artifacts') })));
  const own = $derived(here.place === 'own' ? here.what : '');
  const ofOne = $derived(level === 'project' && is !== 'artifacts'); // it is about one repository, also when all projects are chosen
</script>

{#snippet actions()}
  {#if ofOne && !here.project && now.all.length > 1}<Pick label={t.project} value={now.now} onchange={(name) => choose(name)}>{#each now.all as name (name)}<option value={name}>{projectName(name)}</option>{/each}</Pick>{/if}
  <Tabs label={t.levels} tabs={levels} value={level} choice />
{/snippet}

{#if is === 'artifacts' && id}
  {#key id}<Artifact {id} back={at(level, 'artifacts')} {onopen} />{/key}
{:else}
  <Page title={t.title} why={level === 'mine' && is === 'memory' ? w.mine.why : t.sees[level]} tabs={parts} tab={is} {actions} data-testid="library-page">
    {#if is === 'artifacts'}
      {#key level}<Artifacts {level} {project} />{/key}
    {:else if level === 'mine'}
      <Mine bind:question={() => id, (q) => go(to('library', 'memory', q))} bind:opened={() => own, (one) => { if (one) open(to('own', one), { replace: !!own }); else if (own) away(); }} />
    {:else if !now.now}
      {#if live.known}<Empty title={f.noWork}>{f.noWorkWhy}{#snippet action()}<Button full onclick={onwork}>{f.newWork}</Button>{/snippet}</Empty>{/if}
    {:else if is === 'memory'}{#key now.now}<Lessons team={now.now} {onopen} />{/key}
    {:else if is === 'code'}{#key now.now}<Code team={now.now} folder={id} />{/key}
    {:else}<MapPage project={now.now} part={is} />{/if}
  </Page>
{/if}
