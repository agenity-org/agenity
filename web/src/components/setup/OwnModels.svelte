<!--
  OwnModels: a server of the person's own with models is connected, by its address (POST /api/v1/setup/models). Has it several, the person chooses one.

    onconnected   (words) it is there
    busy          it is being asked
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import { ask } from '../../lib/setup.js';
  import w from '../../words/setup.js';
  import './setup.css';
  let { onconnected = () => {}, busy = $bindable(false) } = $props();
  const m = w.models;
  let own = $state({ name: '', address: '', key: '', model: '' }), models = $state([]), refused = $state('');

  async function saves(event) {
    event.preventDefault();
    if (busy) return;
    busy = true; refused = '';
    try {
      const answer = await ask('/setup/models', 'POST', own);
      if (answer.models) { models = answer.models; own.model = models[0]; } else await onconnected(m.ownWith(own.name.trim() || own.address, answer.model));
    } catch (e) { refused = e?.message || String(e); }
    busy = false;
  }
  function otherAddress() { models = []; own.model = refused = ''; }
</script>

<form class="form" onsubmit={saves}>
  <h3>{m.ownTitle}</h3>
  <p>{m.ownHow}</p>
  {#if models.length}
    <Field label={m.which}><select bind:value={own.model}>{#each models as id (id)}<option>{id}</option>{/each}</select></Field>
  {:else}
    <Field label={m.address}><input type="text" inputmode="url" bind:value={own.address} placeholder="https://models.example.com/v1" autocomplete="off" autocapitalize="off" spellcheck="false" /></Field>
    <Field label={m.keyIf}><input type="password" bind:value={own.key} autocomplete="off" /></Field>
    <Field label={m.name}><input type="text" bind:value={own.name} placeholder={m.example} autocomplete="off" /></Field>
  {/if}
  {#if refused}<p class="bad" role="alert">{refused}</p>{/if}
  <div class="buttons">
    <Button full {busy} disabled={!own.address.trim()} type="submit">{busy ? w.asking : w.connect}</Button>
    {#if models.length}<Button quiet onclick={otherAddress}>{m.another}</Button>{/if}
  </div>
</form>
