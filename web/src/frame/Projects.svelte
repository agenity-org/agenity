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
    {#if project.all.length}
      <Rows label={f.projects}>
        {#each project.all as name (name)}
          {#snippet faces()}<Faces people={inIt(name)} size={28} />{/snippet}
          <Row title={projectName(name)} more={f.manyAgents(many(name))} current={name === here.project} onclick={() => opens(name)} tail={inIt(name).length > 1 ? faces : undefined} />
        {/each}
      </Rows>
    {:else if live.known}<Empty title={f.noWork}>{f.noWorkWhy}</Empty>{/if}
    {#if project.all.length > 1}<p class="gap"><Button href={to('waits')} onclick={(e) => { if (plain(e)) choose(''); }}>{f.waits}</Button></p>{/if}
    <Elsewhere onlook={opens} />
    <section aria-labelledby="with-others">
      <h2 id="with-others">{f.withOthers}</h2>
      <p>{f.withOthersWhy}</p>
      <Button onclick={() => withOthers()}>{f.openWithOthers}</Button>
    </section>
  </div>
</div>

<style>
  .projects { flex: 1; min-height: 0; overflow-y: auto; }
  .in { max-width: 44rem; padding: var(--s3) var(--side) var(--s6); }
  .gap { margin-top: var(--s5); }
  section { margin-top: var(--s6); }
  h2 { margin: 0 0 6px; font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); }
  p { margin: 0 0 var(--s3); color: var(--soft); }
</style>
