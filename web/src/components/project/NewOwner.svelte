<!--
  NewOwner: nobody who owns a project uses this Agenity any more. The first person makes somebody else its owner, who can be themselves.

    team            the project
    ondone(name)    it has one
-->
<script>
  import { people } from '../../lib/people.svelte.js';
  import { ask } from '../../lib/setup.js';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import { w } from '../../words/index.js';

  let { team, ondone = () => {} } = $props();
  const p = w.people.inProject;
  let open = $state(false), busy = $state(false), wrong = $state(''), whom = $state('');
  const here = $derived(people().people.filter((one) => !one.out));

  async function make(e) {
    e.preventDefault();
    if (busy) return;
    busy = true; wrong = '';
    try { const got = await ask(`/teams/${encodeURIComponent(team)}/people`, 'POST', { who: whom, may: 'owns' }); open = false; ondone(got.name); } catch (e) { wrong = e?.message || String(e); }
    busy = false;
  }
</script>

{#if open}
  <form onsubmit={make}>
    <p>{p.newOwnerWhy}</p>
    <Field label={p.who}><select bind:value={whom} required><option value="" disabled>{p.choose}</option>{#each here as one (one.id)}<option value={one.id}>{one.shown}</option>{/each}</select></Field>
    {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
    <div class="acts"><Button full type="submit" {busy}>{p.makeOwner}</Button><Button onclick={() => (open = false)}>{p.keep}</Button></div>
  </form>
{:else}<Button label={p.newOwnerOf(team)} onclick={() => { wrong = whom = ''; open = true; }}>{p.newOwner}</Button>{/if}

<style>
  form { max-width: 40rem; padding: var(--s4); background: var(--tint); }
  p { margin: 0 0 var(--s3); color: var(--soft); }
  .wrong { margin-top: var(--s2); color: var(--red); font-weight: var(--w-strong); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s3); }
</style>
