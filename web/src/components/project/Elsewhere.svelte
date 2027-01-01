<!--
  Elsewhere: the projects of others, for the person whose Agenity it is. They read the name and who owns it, and nothing of what is in it. To look into
  one is something they do and give a reason for, and its owners read both (docs/adr/0062). Where no owner is left, they choose another one.

    nobodys   only those that have no owner any more: what the page of the people shows of them
-->
<script>
  import { live, refresh } from '../../lib/live.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { ask } from '../../lib/setup.js';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import { w } from '../../words/index.js';
  import NewOwner from './NewOwner.svelte';

  let { onlook = () => {}, nobodys = false } = $props(); // (name): it is open now
  const p = w.people.inProject, id = $props.id();
  const all = $derived(nobodys ? live.elsewhere.filter((one) => one.pass_on) : live.elsewhere), title = $derived(nobodys ? p.nobodys : p.elsewhere);
  let into = $state(''), why = $state(''), wrong = $state(''), busy = $state(false);

  async function look(e, name) {
    e.preventDefault();
    if (busy) return;
    busy = true; wrong = '';
    try { await ask(`/teams/${encodeURIComponent(name)}/open`, 'POST', { why: why.trim() }); await refresh(); into = ''; onlook(name); } catch (e) { wrong = e?.message || String(e); }
    busy = false;
  }
</script>

{#if all.length}
  <section aria-labelledby="{id}-title" data-testid={nobodys ? 'nobodys' : 'elsewhere'}>
    <h2 id="{id}-title">{title}</h2>
    {#if !nobodys}<p>{p.elsewhereWhy}</p>{/if}
    <Rows label={title}>
      {#each all as one (one.name)}
        {#snippet asks()}<Button quiet label={p.lookInto(projectName(one.name))} aria-expanded={into === one.name} onclick={() => { into = into === one.name ? '' : one.name; why = wrong = ''; }}>{p.look}</Button>{/snippet}
        <Row title={projectName(one.name)} more={nobodys ? '' : p.owners(one.owners)} tail={nobodys ? undefined : asks}>
          {#if into === one.name}
            <form onsubmit={(e) => look(e, one.name)}>
              <Field label={p.why} why={p.whyWhy} trouble={wrong}><input type="text" bind:value={why} maxlength="250" required autocomplete="off" /></Field>
              <div class="acts"><Button full type="submit" {busy}>{p.look}</Button><Button onclick={() => (into = '')}>{p.keep}</Button></div>
            </form>
          {/if}
          {#if one.pass_on}<NewOwner team={one.name} ondone={refresh} />{/if}
        </Row>
      {/each}
    </Rows>
  </section>
{/if}

<style>
  section { margin-top: var(--s6); }
  h2 { margin: 0 0 6px; font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); }
  p { margin: 0 0 var(--s3); color: var(--soft); }
  form { max-width: 40rem; margin-bottom: var(--s3); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s3); }
</style>
