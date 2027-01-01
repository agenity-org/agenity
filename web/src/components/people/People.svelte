<!--
  People: who is in the chosen project and what they may do there, who can use this Agenity at all, and which roles its agents have. With no project
  chosen each one stands there with who is in it. The person's own name and devices stand under their picture.
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Page from '../../parts/Page.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import { here, to } from '../../lib/here.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { several, tellsApart } from '../../lib/people.svelte.js';
  import { project, projectName } from '../../lib/project.svelte.js';
  import { inIt } from '../../lib/rights.svelte.js';
  import { w } from '../../words/index.js';
  import Faces from '../project/Faces.svelte';
  import InProject from '../project/People.svelte';
  import WsPeople from '../ws/WsPeople.svelte';
  import WsRoles from '../ws/WsRoles.svelte';
  import Set from '../settings/Set.svelte';
  let { tab = 'people' } = $props();
  const t = w.people.page, TABS = ['people', 'roles'].map((id) => ({ id, label: t.tabs[id], href: to('people', id) }));
  // Of one project this page tells who is in it, of several it leads there. Where one person uses Agenity nobody is told apart.
  const all = $derived(project.all.filter((name) => live.rights?.[name])), one = $derived(all.includes(here.project) ? here.project : (all.length === 1 ? all[0] : ''));
</script>

<Page title={t.title} tabs={TABS} tab={tab === 'roles' ? 'roles' : 'people'} data-testid="people-page">
  <Set>
    {#if tab === 'roles'}<WsRoles />
    {:else if tellsApart()}
      {#if several() && one && live.rights?.[one]}{#key one}<InProject team={one} />{/key}
      {:else if several() && all.length}
        <section aria-labelledby="in-projects" data-testid="in-projects">
          <h2 id="in-projects">{t.inProjects}</h2>
          <Rows label={t.inProjects}>
            {#each all as name (name)}
              {#snippet faces()}<Faces people={inIt(name)} size={28} />{/snippet}
              <Row title={projectName(name)} href={to('people', '', '', { project: name })} tail={faces} />
            {/each}
          </Rows>
        </section>
      {/if}
      {#if several() && here.project && live.rights?.[here.project]}<p class="all"><Button quiet href={to('people', '', '', { project: '' })}>{t.everybody}</Button></p>
      {:else}<section aria-label={t.inAgenity}>
        {#if several()}<h2>{t.inAgenity}</h2>{/if}
        <WsPeople />
      </section>{/if}
    {:else}<p class="lede">{t.alone}</p>{/if}
  </Set>
</Page>

<style>
  .all { margin-top: var(--s5); }
  section:not(:first-child), :global([data-testid='project-people']) + section { margin-top: var(--s6); }
  h2 { margin: 0 0 var(--s2); font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); }
</style>
