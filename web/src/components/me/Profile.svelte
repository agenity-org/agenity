<!-- Profile: who this person is here, in which projects they are, where they are signed in, and the way out. -->
<script>
  import Button from '../../parts/Button.svelte';
  import Face from '../../parts/Face.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import { leave } from '../../frame/does.svelte.js';
  import { here, to } from '../../lib/here.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { people, several, tellsApart } from '../../lib/people.svelte.js';
  import { project, projectName } from '../../lib/project.svelte.js';
  import { inIt } from '../../lib/rights.svelte.js';
  import { who } from '../../lib/who.svelte.js';
  import { w } from '../../words/index.js';
  import Set from '../settings/Set.svelte';
  import WsPeople from '../ws/WsPeople.svelte';
  const me = $derived(who()), name = $derived(me?.name || people().me?.shown || '');
  // Alone one owns all of them, and that says nothing.
  const mine = $derived(!several() ? [] : project.all.filter((id) => !here.project || id === here.project).map((id) => ({ id, me: inIt(id).find((p) => p.you) })).filter((p) => p.me));
</script>

<Set>
  <div class="who">
    <Face person {name} letters={me?.letters ?? ''} size={64} />
    <div>
      {#if name}<strong data-testid="me-name">{name}</strong>{:else}<p>{w.me.noName}</p>{/if}
      {#if me?.address && me.address !== name}<p>{me.address}</p>{/if}
    </div>
    {#if several() && people().me?.first}<p class="first">{w.me.first}</p>{/if}
    {#if me?.signOut || live.takesToken}<span class="out"><Button danger sign="out" onclick={leave}>{w.frame.signOut}</Button></span>{/if}
  </div>
  {#if tellsApart()}<WsPeople />{/if}
  {#if mine.length}
    <section aria-labelledby="my-projects">
      <h3 id="my-projects">{w.me.projects}</h3>
      <Rows label={w.me.projects} data-testid="my-projects">
        {#each mine as one (one.id)}
          {#snippet may()}<span class="may">{w.people.inProject.rights[one.me.may] ?? w.me.also}</span>{/snippet}
          <Row title={projectName(one.id)} href={to('users', '', '', { project: one.id })} tail={may} />
        {/each}
      </Rows>
    </section>
  {/if}
</Set>

<style>
  .who { display: grid; grid-template: 'face name out' auto 'face first out' auto / auto 1fr auto; align-items: center; column-gap: var(--s4); margin-bottom: var(--s3); }
  .who > :global(:first-child) { grid-area: face; }
  .who > div { grid-area: name; min-width: 0; overflow-wrap: anywhere; }
  .first { grid-area: first; }
  strong { font-size: var(--title); }
  p, .may { color: var(--soft); }
  section { margin-top: var(--s4); }
  h3 { margin: 0; font-size: 1.0625rem; }
  .out { grid-area: out; }
  @container set (max-width: 600px) { .who { grid-template-areas: 'face name out' 'first first first'; row-gap: var(--s2); } }
</style>
