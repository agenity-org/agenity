<!--
  Keys: what is kept encrypted for all agents of this installation (docs: the vault). A value goes in and is never shown again.
    onread   (how many there are)
    besides  the IDs of those that stand elsewhere on the page
-->
<script>
  import { onMount } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import AskFirst from '../ws/AskFirst.svelte';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  let { onread = () => {}, besides = [] } = $props();
  const t = w.settings, empty = () => ({ provider: kinds[0]?.id ?? '', label: '', env_var: '', value: '' });
  let every = $state.raw([]), kinds = $state.raw([]), form = $state(null), trouble = $state(''), busy = $state(false), asking = $state.raw(null);
  const all = $derived(every.filter((k) => !besides.includes(k.id)));
  const nameOf = (k) => k.label || k.provider_label || k.provider;

  async function read() {
    try { const got = await ask('/vault'); every = Array.isArray(got) ? got : []; onread(all.length); } catch (e) { trouble = t.notRead(e.message); }
  }
  onMount(async () => {
    read();
    try { const got = await ask('/vault/providers'); kinds = Array.isArray(got) ? got : []; } catch { /* then there is nothing to choose from, and the reason stands above */ }
  });
  async function save(e) {
    e.preventDefault();
    busy = true; trouble = '';
    try { await ask('/vault', 'POST', form); form = null; await read(); } catch (e) { trouble = e.message; }
    busy = false;
  }
  async function drop(k) {
    asking = null; trouble = '';
    try { await ask(`/vault/${encodeURIComponent(k.id)}`, 'DELETE'); } catch (e) { trouble = e.message; }
    read();
  }
  function takes(id) {
    const kind = kinds.find((k) => k.id === id);
    if (kind && !form.env_var) form.env_var = kind.default_env;
  }
</script>

<p class="soft">{t.keys.why}</p>
<Rows>
  {#each all as k (k.id)}
    <Row title={nameOf(k)} more={[k.label && (k.provider_label || k.provider), k.env_var, k.created_at && t.keys.since(new Date(k.created_at).toLocaleDateString())].filter(Boolean).join(' · ')}>
      {#snippet tail()}<Button danger aria-label={t.keys.deleteOf(nameOf(k))} onclick={() => (asking = k)}>{t.keys.delete}</Button>{/snippet}
    </Row>
  {/each}
</Rows>
{#if trouble}<p class="bad" role="alert">{trouble}</p>{/if}
{#if form}
  <form onsubmit={save}>
    <Field label={t.keys.from}>
      <select bind:value={form.provider} onchange={(e) => takes(e.currentTarget.value)}>{#each kinds as k (k.id)}<option value={k.id}>{k.label}</option>{/each}</select>
    </Field>
    <Field label={t.keys.label}><input bind:value={form.label} autocomplete="off" /></Field>
    <Field label={t.keys.variable} code><input bind:value={form.env_var} autocomplete="off" autocapitalize="off" spellcheck="false" /></Field>
    <Field label={t.keys.value} code><input type="password" bind:value={form.value} autocomplete="off" /></Field>
    <div class="does">
      <Button full type="submit" disabled={!form.value} {busy}>{busy ? t.saving : t.save}</Button>
      <Button onclick={() => (form = null)}>{w.parts.cancel}</Button>
    </div>
  </form>
{:else}<div class="does"><Button sign="plus" onclick={() => (form = empty())}>{t.keys.add}</Button></div>{/if}
{#if asking}<AskFirst title={t.keys.sure(nameOf(asking))} text={t.keys.sureWhy} yes={t.keys.delete} danger onyes={() => drop(asking)} onno={() => (asking = null)} />{/if}

<style>
  .soft { color: var(--soft); font-size: var(--small); }
  .bad { color: var(--red); font-weight: var(--w-strong); }
  form { margin-top: var(--s4); }
  .does { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s4); }
</style>
