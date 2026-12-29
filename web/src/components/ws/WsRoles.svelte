<!-- WsRoles: the roles of a project and the skills that come with each. A tick is saved at once. -->
<script>
  import { ask } from '../../lib/setup.js';

  const AREAS = [['leadership', 'Who leads'], ['methodology', 'How the work goes'], ['engineering', 'Who builds'], ['operations', 'Who runs it'], ['quality', 'Who checks']];
  let roles = $state([]);
  let skills = $state([]);
  let loading = $state(true);
  let error = $state('');
  let saving = $state('');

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
{#if error}<p class="bad" role="alert">{error} <button class="link" onclick={load}>Try again</button></p>{/if}
{#if loading}<p class="lede" role="status">Loading…</p>{/if}
{#each AREAS as [area, title] (area)}
  {@const here = roles.filter((r) => r.category === area)}
  {#if here.length}
    <h3>{title}</h3>
    <ul>
      {#each here as r (r.id)}
        <li>
          <details>
            <summary><b>{r.name}</b><span>{says(r)}</span></summary>
            {#if r.description}<p>{r.description}</p>{/if}
            <fieldset disabled={saving === r.id}>
              <legend>Skills it comes with</legend>
              {#each skills as s (s.id)}
                <label title={s.description}><input type="checkbox" checked={has(r, s.id)} onchange={() => tick(r, s.id)} /> {s.name}</label>
              {/each}
            </fieldset>
          </details>
        </li>
      {/each}
    </ul>
  {/if}
{/each}

<style>
  h3 { margin: 1.3rem 0 0.4rem; font-size: 0.86rem; font-weight: 600; color: var(--calm-fg-muted); }
  ul { margin: 0; padding: 0; list-style: none; border: 1px solid var(--calm-border); border-radius: 12px; overflow: hidden; }
  li + li { border-top: 1px solid var(--calm-border); }
  summary { display: grid; grid-template-columns: 12rem minmax(0, 1fr); gap: 0.2rem 1rem; align-items: baseline; padding: 0.7rem 1rem; cursor: pointer; list-style: none; font-size: 0.9rem; }
  summary::-webkit-details-marker { display: none; }
  summary:hover { background: var(--calm-surface-2); }
  summary b { font-weight: 600; }
  summary span { color: var(--calm-fg-muted); font-size: 0.84rem; }
  details p { margin: 0; padding: 0.2rem 1rem 0.6rem; color: var(--calm-fg-muted); font-size: 0.88rem; line-height: 1.5; }
  fieldset { margin: 0; padding: 0 1rem 0.9rem; border: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(13rem, 1fr)); gap: 0.1rem 1rem; }
  legend { padding: 0 0 0.3rem; font-size: 0.8rem; font-weight: 600; color: var(--calm-fg-muted); }
  label { display: flex; align-items: center; gap: 0.5rem; min-height: 34px; font-size: 0.88rem; cursor: pointer; }
  input { width: 17px; height: 17px; accent-color: var(--calm-primary); }
  .bad { color: var(--calm-danger-text); }
  .link { padding: 0; border: 0; background: none; color: inherit; font: inherit; text-decoration: underline; cursor: pointer; }
  @media (max-width: 700px) { summary { grid-template-columns: 1fr; padding: 0.8rem 0.9rem; } label { min-height: 44px; } }
</style>
