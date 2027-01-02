<!-- Projects: all of them with the people in them, those of others for the first person, and the ones that lie on a Git server for several Agenities. -->
<script>
  import Button from '../parts/Button.svelte';
  import Empty from '../parts/Empty.svelte';
  import Row from '../parts/Row.svelte';
  import Rows from '../parts/Rows.svelte';
  import { go, here, plain, stays, to } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { inIt } from '../lib/rights.svelte.js';
  import { choose, project, projectName } from '../lib/project.svelte.js';
  import { w } from '../words/index.js';
  import { newWork, withOthers } from './does.svelte.js';
  import Head from './Head.svelte';
  import Elsewhere from '../components/project/Elsewhere.svelte';
  import Faces from '../components/project/Faces.svelte';
  const f = w.frame, many = (name) => live.sessions.filter((s) => s.team === name && !s.exited).length;
  function opens(name) { choose(name); go(to('home')); }
</script>

<div class="projects" {@attach stays('projects')}>
  <Head title={f.projects}>{#snippet actions()}<Button sign="plus" onclick={newWork}>{f.newWork}</Button>{/snippet}</Head>
  <div class="in">
    {#if !project.all.length && live.known}<Empty title={f.noWork}>{f.noWorkWhy}</Empty>{/if}
    {#if project.all.length || live.known}
      <Rows label={f.projects}>
        {#each project.all as name (name)}
          {#snippet faces()}<Faces people={inIt(name)} size={28} />{/snippet}
          <Row title={projectName(name)} more={f.manyAgents(many(name))} current={name === here.project} onclick={() => opens(name)} tail={inIt(name).length > 1 ? faces : undefined} />
        {/each}
        <!-- What is about several of them stands behind them, one thing to press each. -->
        {#snippet waiting()}<Button href={to('waits')} label={`${f.openWithOthers}: ${f.waits}`} onclick={(e) => { if (plain(e)) choose(''); }}>{f.openWithOthers}</Button>{/snippet}
        {#snippet shared()}<Button label={`${f.openWithOthers}: ${f.withOthers}`} onclick={() => withOthers()}>{f.openWithOthers}</Button>{/snippet}
        {#if project.all.length > 1}<Row title={f.waits} tail={waiting} />{/if}
        <Row title={f.withOthers} more={f.withOthersWhy} tail={shared} />
      </Rows>
    {/if}
    <Elsewhere onlook={opens} />
  </div>
</div>

<style>
  .projects { flex: 1; min-height: 0; overflow-y: auto; }
  .in { padding: var(--s3) var(--side) var(--s6); }
</style>
