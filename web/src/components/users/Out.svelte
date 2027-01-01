<!--
  Out: somebody is blocked for a while, or removed. Before that the page knows what else goes with them: a project that they alone own gets somebody
  else, and the first person says what of their Git accounts stays.

    all     as the daemon says it (GET /api/v1/access)
    user    one of the list, see Users.svelte
    what    'block' or 'remove'
    onclose (done)
-->
<script>
  import { onMount } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import { people } from '../../lib/people.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import { endOf } from './given.js';
  import Wrong from './Wrong.svelte';
  let { all, user, what, busy = false, no = null, does, onclose } = $props();
  const t = w.users, p = w.people, blocks = $derived(what === 'block');
  const at = $derived(`/people/${encodeURIComponent(user.id)}`);

  const others = $derived(people().people.filter((one) => !one.out && one.id !== user.id));
  const isHere = (id) => id === user.id || others.some((one) => one.id === id);
  const owners = $derived(all.grants.filter((one) => one.kind === 'person' && one.scope === 'project' && one.role === 'owns' && !one.until && isHere(one.who)));
  const alone = $derived(user.kind !== 'person' ? [] : owners.filter((one) => one.who === user.id && !owners.some((other) => other.project === one.project && other.who !== user.id)).map((one) => one.project));
  let heirs = $state({}), days = $state(''), git = $state([]), knows = $state(false), why = $state('');
  onMount(async () => {
    if (!blocks && user.kind === 'person' && people().me?.first) try { git = (await ask(`${at}/git`)).accounts ?? []; } catch (e) { why = e.message; return; }
    knows = true;
  });

  const ready = $derived(knows && alone.every((project) => heirs[project]));
  async function goes() {
    if (!ready || busy) return;
    const to = { owners: Object.fromEntries(alone.map((project) => [project, heirs[project]])) };
    const done = user.kind === 'mail' ? await does(`/access/mail/${encodeURIComponent(user.id)}`, 'DELETE', undefined, 'out')
      : blocks ? await does(`${at}/block`, 'POST', { ...to, ...(days && { until: endOf(+days) }) }, 'out')
      : await does(at, 'DELETE', { ...to, git: Object.fromEntries(git.map((one) => [one.id, one.keep ? 'keep' : 'away'])) }, 'out');
    if (done) onclose(true);
  }
</script>

{#snippet foot()}<Button danger {busy} disabled={!ready} onclick={goes}>{blocks ? t.block : t.remove}</Button><Button onclick={() => onclose(false)}>{t.keep}</Button>{/snippet}
<Sheet small title={(blocks ? t.blocks : t.removes)(user.name)} onclose={() => onclose(false)} actions={foot} data-testid="user-out">
  <p>{blocks ? t.blockWhy : user.state === 'waits' ? t.waitsWhy : t.removeWhy}</p>
  {#if blocks}<Field label={t.how}><select bind:value={days}><option value="">{t.open}</option>{#each Object.entries(t.ends) as [n, label] (n)}<option value={n}>{label}</option>{/each}</select></Field>{/if}
  {#if alone.length}
    <fieldset>
      <legend>{t.heirs}</legend>
      {#if others.length}
        {#each alone as project (project)}
          <Field label={projectName(project)}><select bind:value={heirs[project]} aria-label={t.heirOf(projectName(project))}><option value={undefined} disabled>{t.choose}</option>{#each others as one (one.id)}<option value={one.id}>{one.me ? t.you(one.shown) : one.shown}</option>{/each}</select></Field>
        {/each}
      {:else}<p>{t.nobodyElse}</p>{/if}
    </fieldset>
  {/if}
  {#if git.length}
    <fieldset>
      <legend>{p.gitLeft(user.name)}</legend>
      {#each git as one (one.id)}<label><input type="checkbox" bind:checked={one.keep} /> <span>{p.gitKeep(one.name)}<small>{p.gitProjects(one.projects)}</small></span></label>{/each}
    </fieldset>
  {/if}
  {#if why}<p role="alert">{why}</p>{/if}
  <Wrong {no} at="out" />
</Sheet>

<style>
  p { margin: 0 0 var(--s3); }
  fieldset { margin: var(--s3) 0 0; padding: 0; border: 0; }
  legend { margin-block-end: var(--s2); padding: 0; font-weight: var(--w-strong); }
  label { display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); cursor: pointer; }
  input { flex: 0 0 auto; width: 20px; height: 20px; margin: 0; accent-color: var(--ink); }
  span { min-width: 0; overflow-wrap: anywhere; }
  small { display: block; color: var(--soft); font-size: var(--small); }
</style>
