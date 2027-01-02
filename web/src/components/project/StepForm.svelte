<!--
  StepForm: a person makes a step with a key, or reads the one that an agent proposes, and accepts it (docs/adr/0059, 1).
  All that decides what happens stands here, and nothing is kept that they have not seen.

    draft     the step, of a template, of a proposal, or as it is
    was       the step of this name that it replaces: what is different stands on top
    title     of the sheet
    help      how one makes a key that can do only this
    all       the answer of GET /api/v1/steps: which keys there are
    onclose
    onsaved   it is accepted
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Words from '../chat/Words.svelte';
  import StepChanges from './StepChanges.svelte';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  let { draft, was, title, help = '', all, onclose = () => {}, onsaved = () => {} } = $props();
  const t = w.steps;
  const lines = (list) => (list || []).join('\n'), list = (text) => text.split('\n').map((l) => l.trim()).filter(Boolean);
  const sourceOf = (k) => (k.from?.kind ? `${k.from.kind}:${k.from.id || ''}` : '');
  const it = $state(untrack(() => {
    const s = JSON.parse(JSON.stringify(draft));
    return { ...s, program: s.program || { text: '' }, minutes: s.minutes || 10, back: s.back || '', place: s.place || '',
      values: (s.values || []).map((v) => ({ ...v, lines: lines(v.of) })), settings: s.settings || [], keys: (s.keys || []).map((k) => ({ ...k, source: sourceOf(k) })),
      hostLines: lines(s.hosts), workLines: lines(s.work?.files), make: s.work?.make || '' };
  }));
  let keys = $state(untrack(() => all?.keys || [])), fresh = $state({ label: '', value: '' });
  let file = $state(''), wrong = $state(''), busy = $state('');

  async function doing(what, does) {
    if (busy) return;
    busy = what; wrong = '';
    try { await does(); } catch (e) { wrong = e.message; }
    busy = '';
  }
  const take = () => doing('file', async () => {
    const got = await ask(`/steps/file?${new URLSearchParams({ repo: it.repo, file })}`);
    it.program = { text: got.text, file, commit: got.commit };
  });
  const saveKey = (k) => doing('key', async () => {
    const got = await ask('/steps/keys', 'POST', { repo: it.repo, label: fresh.label, value: fresh.value });
    keys = [...keys, got]; k.source = `vault:${got.id}`; fresh = { label: '', value: '' };
  });
  const accept = () => doing('accept', async () => {
    const files = list(it.workLines);
    const step = {
      repo: it.repo, name: it.name.trim(), does: it.does.trim(), program: it.program, place: it.place.trim(), minutes: Number(it.minutes), back: it.back.trim(), undoes: it.undoes || '', at: it.at || '', tools: it.tools || [], never: !!it.never,
      values: it.values.map((v) => ({ name: v.name, about: v.about || '', kind: v.kind, ...(v.kind === 'list' ? { of: list(v.lines) } : {}), ...(v.kind === 'number' ? { least: Number(v.least) || 0, most: Number(v.most) || 0 } : {}) })),
      settings: it.settings.map((s) => ({ name: s.name, about: s.about || '', text: s.text || '' })),
      keys: it.keys.map((k) => { const [kind, ...id] = k.source.split(':'); return { name: k.name, about: k.about || '', file: !!k.file, from: { kind, id: id.join(':') } }; }),
      hosts: list(it.hostLines), ...(files.length ? { work: { files, make: it.make.trim() } } : {}),
    };
    await ask('/steps', 'POST', step);
    onsaved();
  });
  const add = { values: () => it.values.push({ name: '', kind: 'list', lines: '' }), settings: () => it.settings.push({ name: '', text: '' }), keys: () => it.keys.push({ name: '', source: '' }) };
</script>

{#snippet group(what, item, own = true)}
  <h4>{t[what]}</h4>
  {#each it[what] as one, i (i)}
    <div class="one">
      {#if one.about}<p class="about">{one.about}</p>{/if}
      {@render item(one)}
      <Button quiet onclick={() => it[what].splice(i, 1)}>{t.away(one.name)}</Button>
    </div>
  {/each}
  {#if own}<Button onclick={add[what]}>{t.addOne[what]}</Button>{/if}
{/snippet}

{#snippet value(v)}
  <div class="two">
    <Field label={t.valueName} code><input bind:value={v.name} autocapitalize="characters" spellcheck="false" /></Field>
    <Field label={t.valueKind}><select bind:value={v.kind}>{#each Object.entries(t.kinds) as [k, name] (k)}<option value={k}>{name}</option>{/each}</select></Field>
  </div>
  {#if v.kind === 'list'}<Field label={t.listOf} code><textarea rows="3" bind:value={v.lines} spellcheck="false"></textarea></Field>
  {:else if v.kind === 'number'}<div class="two"><Field label={t.least}><input type="number" min="0" bind:value={v.least} /></Field><Field label={t.most}><input type="number" min="0" bind:value={v.most} /></Field></div>{/if}
{/snippet}

{#snippet setting(s)}
  <div class="two">
    <Field label={t.valueName} code><input bind:value={s.name} spellcheck="false" /></Field>
    <Field label={s.name || t.settings} code><input bind:value={s.text} spellcheck="false" /></Field>
  </div>
{/snippet}

{#snippet key(k)}
  <div class="two">
    <Field label={t.valueName} code><input bind:value={k.name} spellcheck="false" /></Field>
    <Field label={t.keyFrom}>
      <select bind:value={k.source}>
        <option value="">{t.choose}</option>
        {#each keys as one (one.id)}<option value={`vault:${one.id}`}>{one.label}</option>{/each}
        {#if all?.git !== false}<option value="git:">{t.git}</option>{/if}
        {#each all?.mounted || [] as name (name)}<option value={`mounted:${name}`}>{t.mounted(name)}</option>{/each}
        <option value="new">{t.newKey}</option>
      </select>
    </Field>
  </div>
  <label class="check"><input type="checkbox" bind:checked={k.file} /> {t.asFile}</label>
  {#if k.source === 'new'}
    <div class="new" data-testid="new-key">
      <Field label={t.keyLabel}><input bind:value={fresh.label} autocomplete="off" /></Field>
      <Field label={t.keyValue} why={t.keyWhy} code><textarea rows="3" bind:value={fresh.value} autocomplete="off" autocapitalize="off" spellcheck="false" class="secret"></textarea></Field>
      <Button busy={busy === 'key'} onclick={() => saveKey(k)}>{t.saveKey}</Button>
    </div>
  {/if}
{/snippet}

<Sheet {title} fixed {onclose}>
  <div class="form" data-testid="step-form">
    {#if was}<StepChanges {was} is={draft} {all} />{/if}
    <Field label={t.name} why={t.nameWhy} code><input bind:value={it.name} autocapitalize="off" spellcheck="false" /></Field>
    <Field label={t.does} why={t.braces}><textarea rows="2" bind:value={it.does}></textarea></Field>
    {@render group('settings', setting)}
    {@render group('keys', key)}
    {#if help}<div class="hint"><Words text={help} /></div>{/if}
    <Field label={t.hosts} why={t.hostsWhy} code><textarea rows="2" bind:value={it.hostLines} spellcheck="false"></textarea></Field>
    {@render group('values', value)}
    <h4>{t.program}</h4>
    <Field label={t.program} why={t.textWhy} code><textarea rows="14" bind:value={it.program.text} spellcheck="false" oninput={() => { it.program.file = ''; it.program.commit = ''; }}></textarea></Field>
    {#if it.program.file}<p class="hint">{t.taken(it.program.file, it.program.commit || '')}</p>{/if}
    <details><summary>{t.fromFile}</summary><Field label={t.path} code><input bind:value={file} placeholder="ops/release.sh" spellcheck="false" /></Field><Button busy={busy === 'file'} disabled={!file} onclick={take}>{t.take}</Button></details>
    <Field label={t.work} why={t.workWhy} code><textarea rows="2" bind:value={it.workLines} spellcheck="false"></textarea></Field>
    {#if it.workLines.trim()}<Field label={t.make} why={t.makeWhy} code><input bind:value={it.make} spellcheck="false" /></Field>{/if}
    <Field label={t.changes} why={t.changesWhy}><input bind:value={it.place} /></Field>
    <div class="two">
      <Field label={t.minutes}><input type="number" min="1" max="120" bind:value={it.minutes} /></Field>
      <Field label={t.back}><input bind:value={it.back} /></Field>
    </div>
    <p class="hint">{t.acceptSays(all?.each || was?.each)}</p>
    {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
  </div>
  {#snippet actions()}<Button full busy={busy === 'accept'} onclick={accept}>{t.accept}</Button>{/snippet}
</Sheet>

<style>
  .form { display: grid; gap: var(--s3); }
  h4 { margin: var(--s3) 0 0; font-size: var(--text); font-weight: var(--w-head); }
  .one { padding: var(--s2) 0; border-top: 1px solid var(--line); }
  .about { margin: 0 0 var(--s1); }
  .form :global(.field + .field) { margin-top: 0; }
  .two { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 12rem), 1fr)); gap: var(--s2); }
  .check { display: flex; align-items: center; gap: var(--s2); min-height: 44px; }
  .check input { width: 20px; height: 20px; }
  .new { padding: var(--s3); border: 1px solid var(--line); display: grid; gap: var(--s2); }
  .secret { -webkit-text-security: disc; }
  .hint { margin: 0; color: var(--soft); overflow-wrap: anywhere; }
  .wrong { margin: 0; color: var(--red); font-weight: var(--w-strong); }
  summary { min-height: 44px; display: flex; align-items: center; cursor: pointer; text-decoration: underline; }
</style>
