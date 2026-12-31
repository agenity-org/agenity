<!-- WsRoles: the roles of a project and the skills that come with each. A tick is saved at once. -->
<script>
  import Button from '../../parts/Button.svelte';
  import Fold from '../../parts/Fold.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { ask } from '../../lib/setup.js';

  const AREAS = [['leadership', 'Who leads'], ['methodology', 'How the work goes'], ['engineering', 'Who builds'], ['operations', 'Who runs it'], ['quality', 'Who checks']];
  let roles = $state([]);
  let skills = $state([]);
  let loading = $state(true);
  let error = $state('');
  let saving = $state('');
  let open = $state('');

  const known = (list) => (Array.isArray(list) ? list.slice() : []).sort((a, b) => (a.sort_order ?? 999) - (b.sort_order ?? 999));
  async function load() {
    error = '';
    try {
      const [r, s] = await Promise.all([ask('/roles'), ask('/skills')]);
      roles = known(r.roles ?? r); skills = known(s.skills ?? s);
    } catch (e) { error = e?.message || String(e); }
    loading = false;
  }
  $effect(() => { load(); });

  const has = (role, id) => !!role.default_skills?.includes(id);
  const says = (role) => skills.filter((s) => has(role, s.id)).map((s) => s.name).join(', ') || 'No skill of its own';
  async function tick(role, id) {
    const default_skills = has(role, id) ? role.default_skills.filter((s) => s !== id) : [...(role.default_skills ?? []), id];
    saving = role.id; error = '';
    try {
      await ask(`/roles/${encodeURIComponent(role.id)}`, 'PUT', { default_skills });
      roles = roles.map((r) => (r.id === role.id ? { ...r, default_skills } : r));
    } catch (e) { error = e?.message || String(e); }
    saving = '';
  }
</script>

<h2>Roles</h2>
<p class="lede">A role is a duty, not an agent. In a small project one agent carries all of them; in a bigger one the lead shares them out.</p>
{#if error}<p class="bad" role="alert">{error} <Button quiet onclick={load}>Try again</Button></p>{/if}
{#if loading}<Waiting what="the roles" rows={5} />{/if}
{#each AREAS as [area, title] (area)}
  {@const here = roles.filter((r) => r.category === area)}
  {#if here.length}
    <h3>{title}</h3>
    {#each here as r (r.id)}
      <Fold level={4} title={r.name} says={says(r)} open={open === r.id} onopen={(on) => (open = on ? r.id : '')}>
        {#if r.description}<p>{r.description}</p>{/if}
        <fieldset disabled={saving === r.id}>
          <legend>Skills it comes with</legend>
          {#each skills as s (s.id)}
            <label title={s.description}><input type="checkbox" checked={has(r, s.id)} onchange={() => tick(r, s.id)} /> {s.name}</label>
          {/each}
        </fieldset>
      </Fold>
    {/each}
  {/if}
{/each}

<style>
  h3 { margin: var(--s5) 0 var(--s1); font-size: var(--small); color: var(--soft); }
  p { max-width: 40rem; color: var(--soft); }
  fieldset { margin: var(--s2) 0 0; padding: 0; border: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(14rem, 1fr)); gap: 0 var(--s4); }
  legend { padding: 0; font-weight: var(--w-strong); }
  label { display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); cursor: pointer; }
  input { flex: 0 0 auto; width: 20px; height: 20px; margin: 0; accent-color: var(--ink); }
  .bad { margin-bottom: var(--s3); color: var(--red); font-weight: var(--w-strong); }
</style>
