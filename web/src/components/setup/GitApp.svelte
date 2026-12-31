<!--
  GitApp: what stands under a GitHub account that Agenity reaches with an App of its own (docs/adr/0053): which repositories, what
  GitHub waits for, and what the agents may do there. Each choice of repositories is one link to the right page of GitHub, and from
  there GitHub leads back to here.

  Props:
    app         as GET /api/v1/git-apps says it
    looking     GitHub is being asked now
    onlook()    ask it again
    onchanged(apps)  the person changed something here
-->
<script>
  import { ask } from '../../lib/setup.js';
  import Button from '../../parts/Button.svelte';
  import w from '../../words/setup.js';

  let { app, looking = false, onlook = () => {}, onchanged = () => {} } = $props();

  const g = w.git.app;
  const FEW = 5; // rows, before the person asks for all
  let all = $state(false);
  let busy = $state(false);
  let error = $state('');
  const rows = $derived(all ? app.repositories : app.repositories.slice(0, Math.max(FEW, app.repositories.filter((r) => r.away).length)));
  const reached = $derived(app.repositories.filter((r) => !r.away).length);
  const troubles = $derived(app.trouble ?? []);
  const works = $derived(app.repositories.filter((r) => r.project && !r.away));
  const closed = $derived(troubles.some((t) => ['gone', 'away'].includes(t.kind))); // it reaches nothing then

  async function workflows(event) {
    const box = event.currentTarget;
    busy = true;
    error = '';
    try {
      onchanged((await ask('/git-apps', 'PATCH', { id: app.id, workflows: box.checked })).apps);
    } catch (e) {
      error = e?.message || String(e);
      box.checked = app.workflows;
    } finally {
      busy = false;
    }
  }
</script>

<div class="app" data-testid="git-app">
  {#each troubles as t (t.kind)}
    <p class="bad">{g.trouble(t, app)} {#if t.page}<Button quiet href={t.page}>{g.help[t.kind] ?? g.help.other(app.server)}</Button>{/if}</p>
  {/each}
  {#if app.clock_off}<p class="bad">{g.clock(app.clock_off, app.server)}</p>{/if}

  {#if !closed && app.looked}
    <p>{g.reaches(reached, app)}</p>
    {#if app.repositories.length}
      <ul aria-label={g.list(app.owner)}>
        {#each rows as r (r.path)}
          <li><a href={r.page}>{r.path}</a>{#if r.away}<span class="bad">{g.away}</span>{:else if r.project}<span>{g.project}</span>{/if}</li>
        {/each}
      </ul>
      {#if rows.length < app.repositories.length}<Button quiet onclick={() => (all = true)}>{g.all(app.repositories.length)}</Button>{/if}
    {/if}
  {/if}
  {#if app.person}<p>{g.connectedBy(app.person)}</p>{/if}
  <div class="links">
    {#if !closed}<Button href={app.choose}>{g.choose(app.server)}</Button>{/if}
    <Button quiet busy={looking} aria-label={g.lookFor(app.owner)} onclick={onlook}>{looking ? g.looking(app.server) : g.look}</Button>
  </div>

  {#if !closed}
    <div class="rule">
      <p>{g.canAll} {g.rule(app.server, app.name.replace(/\[bot\]$/, ''))}</p>
      <p class="soft">{#if app.server === 'github.com' && app.repositories.some((r) => r.private)}{g.rulePrivate}{' '}{/if}{g.looksItself}</p>
      {#if works.length}
        <ul aria-label={g.rules}>
          {#each works.slice(0, FEW) as r (r.path)}<li><a href="{r.page}/settings/rules" target="_blank" rel="noopener noreferrer">{g.ruleFor(r.path)}</a></li>{/each}
        </ul>
      {/if}
    </div>
    <label class="tick"><input type="checkbox" checked={app.workflows} disabled={busy || app.mine === false} onchange={workflows} /> <span>{g.workflows}<small>{g.workflowsWhy}{#if app.mine === false}{' '}{g.notMine(app.person)}{/if}</small></span></label>
  {/if}
  {#if error}<p class="bad" role="alert">{error}</p>{/if}
  {#each app.tokens ?? [] as t (t.id)}
    <p>{t.projects.length ? g.stillToken(t.name, t.projects) : t.agents?.length ? g.stillAgents(t.name, t.agents) : g.noToken(t.name)}
      {#if !t.projects.length && !t.agents?.length}<Button quiet href="https://{app.server}/settings/tokens" target="_blank" rel="noopener noreferrer">{g.endToken(app.server)}</Button>{/if}</p>
  {/each}
</div>

<style>
  .app { flex: 0 0 100%; min-width: 0; padding-bottom: var(--s2); }
  .app > :global(* + *) { margin-top: var(--s2); }
  p, li { font-size: var(--small); overflow-wrap: anywhere; }
  ul { border: 0; }
  li { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--s3); min-height: var(--size-tap); border-top: 1px solid var(--line); }
  li a { display: inline-flex; align-items: center; min-height: var(--size-tap); color: var(--ink); font-weight: var(--w-strong); text-underline-offset: 3px; }
  li span { color: var(--soft); }
  li .bad { color: var(--red); padding-bottom: var(--s2); }
  .rule > * + * { margin-top: var(--s2); }
  .soft { color: var(--soft); }
  .links { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s4); }
  .tick small { display: block; color: var(--soft); font-size: var(--small); }
</style>
