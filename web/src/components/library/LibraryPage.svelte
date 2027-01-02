<!--
  LibraryPage: what agents make, and what is known (docs/adr/0068). Whose it is, one's own, that of the projects or the organization's, is a kind of
  the filter at the top (docs/adr/0074). Beside the title stand the parts that this level has. What was asked, what stands in the middle of the map and which source lies open are in the
  address (`map`, `document`, `own`), so an answer can be sent and gone back to.
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Page from '../../parts/Page.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import { LEVELS, PARTS, usual } from '../../lib/artifacts.svelte.js';
  import { aboutOne, offers } from '../../lib/filter.svelte.js';
  import { away, go, here, open, sift, to } from '../../lib/here.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { project as now } from '../../lib/project.svelte.js';
  import { size } from '../../lib/size.svelte.js';
  import { w } from '../../words/index.js';
  import Artifact from './Artifact.svelte';
  import Artifacts from './Artifacts.svelte';
  import Code from './Code.svelte';
  import Lessons from './Lessons.svelte';
  import Loose from './Loose.svelte';
  import MapPage from './MapPage.svelte';
  import Mine from './Mine.svelte';
  let { project = '', tab = 'artifacts', id = '', onopen = () => {}, onwork = () => {} } = $props();
  const f = w.frame, t = w.artifacts, m = w.mine;

  const map = $derived(here.under.place === 'map');
  const part = $derived(!map ? tab : !here.under.what && here.under.part ? 'relations' : 'files'); // the answer stands with the files, the map alone is the relations
  const asked = $derived(here.asks.of);
  const level = $derived(!map && Object.hasOwn(LEVELS, asked) ? asked : map ? 'project' : usual(part));
  const is = $derived(PARTS[level].includes(part) ? part : 'artifacts');
  /** An address says whose it is only where that is not what everybody expects. */
  const at = (l, p) => to('library', p, '', { of: l === usual(p) ? '' : l });
  const parts = $derived(PARTS[level].map((p) => ({ id: p, label: t.tabs[p], href: at(level, p) })));
  const levels = Object.keys(LEVELS).map((l) => ({ id: l, label: t.level[l], title: t.sees[l] }));
  /** Where that level has the same part one stays on it, with all else that is chosen. */
  const choose = (l) => (here.place === 'library' && PARTS[l].includes(is) ? sift({ of: l === usual(is) ? '' : l }) : go(at(l, PARTS[l].includes(is) ? is : 'artifacts')));
  offers(() => (is === 'artifacts' && id ? [] : [{ id: 'of', label: t.levels, usual: 'project', value: level, options: levels, onchange: choose, first: true, linked: true }]));
  const own = $derived(here.place === 'own' ? here.what : '');
  const ofOne = $derived(level === 'project' && is !== 'artifacts'); // it is about one repository, also when all projects are chosen
  aboutOne(() => ofOne);
  let comes = $state(false); // what the page is about is asked: how artifacts come in, who finds what is connected, what agents get of what one has said
  let mine = $state(); // the page of what is theirs: what one does there stands in the head
  const asks = $derived({ artifacts: t.comes, sources: now.now && w.sources.about, memory: level === 'mine' && m.about });
  let loose = $state(false); // some of what is shown belongs to no project
</script>

{#snippet writes()}{m.add}{/snippet}
{#snippet actions()}
  {#if is === 'artifacts' && loose}<Button quiet href={to('library', 'loose')}>{w.loose.sort}</Button>{/if}
  {#if level === 'mine' && is === 'memory' && mine?.head.known}
    <Button sign={mine.head.off ? 'check' : undefined} aria-pressed={mine.head.off} busy={mine.head.busy} onclick={mine.head.turns}>{m.off}</Button>
    <Button sun sign="plus" label={size.tight ? m.add : undefined} onclick={mine.head.writes} children={size.tight ? undefined : writes} />
  {/if}
  {#if asks[is]}<Button quiet sign="question" label={asks[is]} onclick={() => (comes = true)} />{/if}
{/snippet}

{#if is === 'artifacts' && id}
  {#key id}<Artifact {id} back={at(level, 'artifacts')} {onopen} />{/key}
{:else}
  <Page title={t.title} tabs={parts} tab={is} {actions} data-testid="library-page">
    {#if is === 'artifacts'}
      {#key level}<Artifacts {level} {project} bind:comes bind:loose />{/key}
    {:else if is === 'loose'}
      <Loose {onwork} />
    {:else if level === 'mine'}
      <Mine bind:this={mine} bind:question={() => id, (q) => go(to('library', 'memory', q))} bind:opened={() => own, (one) => { if (one) open(to('own', one), { replace: !!own }); else if (own) away(); }} />
    {:else if !now.now}
      {#if live.known}<Empty title={f.noWork}>{f.noWorkWhy}{#snippet action()}<Button full onclick={onwork}>{f.newWork}</Button>{/snippet}</Empty>{/if}
    {:else if is === 'memory'}{#key now.now}<Lessons team={now.now} {onopen} />{/key}
    {:else if is === 'code'}{#key now.now}<Code team={now.now} folder={id} />{/key}
    {:else}<MapPage project={now.now} part={is} />{/if}
  </Page>
  {#if comes && is === 'sources'}
    <Sheet title={w.sources.about} onclose={() => (comes = false)}>
      <div class="about">
        <h3>{w.sources.title}</h3>
        <p>{w.sources.lede}</p>
        <p>{w.sources.whose}</p>
        <p>{w.sources.says}</p>
        <h3>{w.library.stores.title}</h3>
        <p>{w.library.stores.lede}</p>
      </div>
    </Sheet>
  {:else if comes && is === 'memory'}
    <Sheet title={m.title} onclose={() => (comes = false)}>
      <div class="about">
        <p>{m.how}</p>
        <h3>{m.off}</h3>
        <p>{m.offHow}</p>
      </div>
    </Sheet>
  {/if}
{/if}

<style>
  .about { display: grid; gap: var(--s3); }
  .about h3 { font-size: 1rem; }
  .about p + h3 { margin-top: var(--s3); }
</style>
