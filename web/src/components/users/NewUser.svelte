<!--
  NewUser: somebody new, with all that they begin with. Where people come in by a link, they get one of their own; where a company signs them in,
  all of it waits until somebody signs in with that address.

    all       as the daemon says it (GET /api/v1/access)
    how       'link' or 'company'
    onclose
    onmade    (what the daemon says, what they are called)
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import { here } from '../../lib/here.svelte.js';
  import { w } from '../../words/index.js';
  import { begins, isPlain } from './given.js';
  import Right from './Right.svelte';
  import Wrong from './Wrong.svelte';
  let { all, how, busy = false, no = null, does, onclose, onmade } = $props();
  const t = w.users, company = $derived(how === 'company'), own = $derived(all.groups.filter((group) => group.source === 'here'));
  let name = $state(''), mail = $state(''), into = $state([]), last = 0;
  const another = () => ({ key: ++last, ...begins(all, here.project) });
  let rights = $state.raw(isPlain(all, here.project) ? [another()] : []); // nobody gets a role in a project that whoever makes them has not looked at
  const ready = $derived(company ? mail.trim() && rights.length : name.trim());

  async function make(e) {
    e.preventDefault();
    if (busy || !ready) return;
    const grants = rights.map(({ role, scope, project, until }) => ({ role, scope, project, until: until || undefined }));
    const got = await does('/people', 'POST', company ? { mail: mail.trim(), grants } : { name: name.trim(), mail: mail.trim(), grants, groups: [...into] }, 'new');
    if (got) onmade(got, company ? mail.trim() : name.trim());
  }
</script>

{#snippet foot()}<Button full {busy} disabled={!ready} onclick={make}>{company ? t.prepares : t.makesLink}</Button><Button onclick={onclose}>{t.keep}</Button>{/snippet}
<Sheet title={t.newUser} fixed {onclose} actions={foot} data-testid="new-user">
  <form onsubmit={make}>
    {#if !company}<Field label={t.name}><input bind:value={name} maxlength="80" autocomplete="off" /></Field>{/if}
    <Field label={t.mail} why={company ? t.newMailWhy : t.mailWhy}><input type="email" bind:value={mail} maxlength="254" autocomplete="off" placeholder="grace@example.org" /></Field>
    <fieldset>
      <legend>{t.given}</legend>
      {#each rights as one (one.key)}
        <Right {all} is={one} onpick={(next) => { rights = rights.map((it) => (it.key === one.key ? { ...it, ...next } : it)); return true; }} onremove={() => { rights = rights.filter((it) => it.key !== one.key); }} />
      {/each}
      <div><Button sign="plus" onclick={() => { rights = [...rights, another()]; }}>{rights.length ? t.another : t.first}</Button></div>
    </fieldset>
    {#if own.length && !company}
      <fieldset>
        <legend>{t.inGroups}</legend>
        {#each own as group (group.id)}<label><input type="checkbox" value={group.id} bind:group={into} /> <span>{group.name}</span></label>{/each}
      </fieldset>
    {/if}
    <Wrong {no} at="new" />
    <button hidden type="submit" aria-hidden="true" tabindex="-1"></button>
  </form>
</Sheet>

<style>
  form { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s4); }
  form > :global(.field.field) { margin-block-start: 0; }
  fieldset { display: grid; gap: var(--s2); min-width: 0; margin: 0; padding: 0; border: 0; container: rights / inline-size; }
  legend { margin-block-end: var(--s1); padding: 0; font-weight: var(--w-strong); }
  label { display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); cursor: pointer; }
  input[type='checkbox'] { flex: 0 0 auto; width: 20px; height: 20px; margin: 0; accent-color: var(--ink); }
  span { min-width: 0; overflow-wrap: anywhere; }
</style>
