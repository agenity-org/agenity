<!--
  Steps: what needs a key in this project (docs/adr/0059): the steps, what an agent proposes, and what ran.

    repo      the address of its repository
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import StepChanges from './StepChanges.svelte';
  import StepForm from './StepForm.svelte';
  import StepRuns from './StepRuns.svelte';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  let { repo } = $props();
  const t = w.steps;
  let all = $state(null), error = $state(''), wrong = $state(''), busy = $state('');
  let over = $state(null); // what lies over the page: { what: 'choose' | 'form' | 'run' | 'drop', step, title, help }
  let values = $state({});

  async function read() {
    const of = repo;
    try { const got = await ask(`/steps?repo=${encodeURIComponent(of)}`); if (of === repo) { all = got; error = ''; } } catch (e) { error = e.message; }
  }
  $effect(() => { repo; all = null; files = {}; read(); });
  $effect(() => onBack(read));
  // A program that came from a file of the project: the step keeps what the person has read, also when the file is another one by now.
  let files = $state({});
  $effect(() => {
    for (const s of all?.steps || []) {
      const file = s.program?.file;
      if (!file || files[file]) continue;
      files[file] = { text: s.program.text };
      ask(`/steps/file?${new URLSearchParams({ repo, file })}`).then((got) => { files[file] = got; }, () => {}); // the step runs all the same
    }
  });
  const other = (s) => s.program?.file && files[s.program.file] && files[s.program.file].text !== s.program.text;
  const moves = $derived(!!all?.runs.some((r) => ['asked', 'waits', 'makes', 'runs'].includes(r.state)));
  $effect(() => { const again = setInterval(read, moves ? 4000 : 60_000); return () => clearInterval(again); });

  async function does(what, path, body) {
    if (busy) return;
    busy = what; wrong = '';
    try { await ask(path, 'POST', body); over = null; } catch (e) { wrong = e.message; }
    busy = '';
    await read();
  }
  const allow = (s, never) => does(`allow ${s.name}`, '/steps/allow', { repo, name: s.name, never });
  function begin(step, from = {}) {
    wrong = '';
    values = Object.fromEntries((step.values || []).filter((v) => v.kind !== 'commit').map((v) => [v.name, from[v.name] ?? (v.kind === 'list' ? v.of[0] : '')]));
    over = { what: 'run', step };
  }
</script>

<div data-testid="steps">
  <div class="line"><h3>{t.title}</h3>{#if all && !all.off}<Button onclick={() => { over = { what: 'choose' }; }}>{t.add}</Button>{/if}</div>
  <p class="hint">{t.lede}</p>
  {#if error}<Trouble title={t.notShown} why={error} onagain={read} />{/if}
  {#if !all && !error}<Waiting what={t.what} />
  {:else if all}
    {#if all.off}<p>{all.off}</p>{/if}
    {#if !over && wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
    {#each all.proposals as s (s.name)}
      {@const was = all.steps.find((o) => o.name === s.name)}
      <div class="step" data-testid="proposal"><b>{s.name}</b><p>{s.does}</p><p class="hint">{t.proposes(calledOf(s.proposed.agent))}</p>
        {#if s.proposed.why}<figure class="hint"><figcaption>{t.writes(calledOf(s.proposed.agent))}</figcaption><blockquote><bdi>{s.proposed.why}</bdi></blockquote></figure>{/if}
        {#if was}<StepChanges {was} is={s} {all} />{/if}
        <div class="acts"><Button full onclick={() => { over = { what: 'form', step: { ...s, never: was?.never }, was, title: s.name }; }}>{t.readIt}</Button><Button onclick={() => does('drop', '/steps/drop', { repo, name: s.name, proposal: true })}>{t.notWanted}</Button></div></div>
    {/each}
    {#each all.steps as s (s.name)}
      <div class="step" data-testid="step"><b>{s.name}</b><p>{s.does}</p>
        {#each s.standing?.length ? s.standing : [null] as one, i (i)}{#if s.accepted}<p class="hint">{one ? t.standing(one) : s.never ? t.who.never : t.who.ask}</p>{/if}{/each}
        {#if !s.accepted}<p class="wrong">{t.nobodys}</p>{/if}
        {#if other(s)}<p>{t.otherFile(s.program.file)} <Button quiet onclick={() => { const got = files[s.program.file]; over = { what: 'form', step: { ...s, program: { text: got.text, file: s.program.file, commit: got.commit } }, was: s, title: s.name }; }}>{t.readNew}</Button></p>{/if}
        <div class="acts">
          {#if !all.off && s.accepted}<Button onclick={() => begin(s)}>{t.run}</Button>{/if}
          <Button onclick={() => { over = { what: 'form', step: s, title: s.name }; }}>{t.change}</Button>
          {#if s.standing?.length}<Button busy={busy === `allow ${s.name}`} onclick={() => allow(s, false)}>{t.asksAgain}</Button>{/if}
          <Button quiet busy={busy === `allow ${s.name}`} onclick={() => allow(s, !s.never)}>{s.never ? t.mayAsk : t.onlyMe}</Button>
          <Button quiet onclick={() => { wrong = ''; over = { what: 'drop', step: s }; }}>{t.drop}</Button>
        </div></div>
    {:else}{#if !all.off && !all.proposals.length}<p>{t.none}</p>{/if}{/each}
    {#if all.runs.length}<h4>{t.runs}</h4><StepRuns runs={all.runs.slice(0, 10)} steps={all.steps} onchange={read} onundo={(step, r) => begin(step, r.values)} />{/if}
  {/if}
</div>

{#if over?.what === 'choose'}
  <Sheet title={t.addWhat} onclose={() => { over = null; }}>
    <ul role="list" class="choose">
      {#each all.templates as one (one.step.name)}<li><Button onclick={() => { over = { what: 'form', step: { ...one.step, repo }, title: one.title, help: one.key }; }}>{one.title}</Button></li>{/each}
      <li><Button onclick={() => { over = { what: 'form', step: { repo, name: '', does: '' }, title: t.own }; }}>{t.own}</Button> <span class="hint">{t.ownSays}</span></li>
    </ul>
  </Sheet>
{:else if over?.what === 'form'}
  <StepForm draft={{ ...over.step, repo }} was={over.was} title={over.title} help={over.help} {all} onclose={() => { over = null; }} onsaved={() => { over = null; read(); }} />
{:else if over?.what === 'run'}
  <Sheet title={t.runWhat(over.step.name)} small onclose={() => { over = null; }}>
    <p>{over.step.does}</p>
    {#each (over.step.values || []).filter((v) => v.kind !== 'commit') as v (v.name)}
      <Field label={v.about || v.name}>
        {#if v.kind === 'list'}<select bind:value={values[v.name]}>{#each v.of as one (one)}<option>{one}</option>{/each}</select>
        {:else}<input bind:value={values[v.name]} inputmode={v.kind === 'number' ? 'numeric' : 'text'} autocapitalize="off" spellcheck="false" placeholder={t.kinds[v.kind]} />{/if}
      </Field>
    {/each}
    {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
    {#snippet actions()}<Button full busy={busy === 'run'} onclick={() => does('run', '/steps/run', { repo, name: over.step.name, values: Object.fromEntries(Object.entries(values).map(([n, v]) => [n, String(v)])) })}>{t.runNow}</Button>{/snippet}
  </Sheet>
{:else if over?.what === 'drop'}
  <Sheet title={t.dropSure(over.step.name)} small onclose={() => { over = null; }}>
    {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
    {#snippet actions()}<Button onclick={() => { over = null; }}>{t.keepIt}</Button><Button danger busy={busy === 'drop'} onclick={() => does('drop', '/steps/drop', { repo, name: over.step.name })}>{t.drop}</Button>{/snippet}
  </Sheet>
{/if}

<style>
  .line { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s2); }
  h3 { margin: 0; font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); }
  h4 { margin: var(--s4) 0 0; font-size: var(--text); font-weight: var(--w-head); }
  p { margin: 0 0 var(--s2); max-width: 64ch; overflow-wrap: anywhere; }
  .hint { font-size: var(--small); color: var(--soft); }
  figure { margin: 0 0 var(--s2); padding-left: var(--s3); border-left: 3px solid var(--line); max-width: 64ch; }
  blockquote { margin: 0; color: var(--ink); overflow-wrap: anywhere; }
  .step { padding: var(--s3) 0; border-top: 1px solid var(--line); }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); }
  .choose { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s2); }
  .wrong { color: var(--red); font-weight: var(--w-strong); }
</style>
