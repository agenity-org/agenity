<!--
  Artifact: one thing that an agent made for a person (docs/adr/0068): how it looks, its versions and two of them side by side, where it stays, how it
  came here and where it is used.

    id      its ID
    back    where all of them stand
    onopen  (number, project) the sheet of a ticket
-->
<script>
  import { untrack } from 'svelte';
  import AsOf from '../../parts/AsOf.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Fold from '../../parts/Fold.svelte';
  import Page from '../../parts/Page.svelte';
  import Pick from '../../parts/Pick.svelte';
  import ProjectMark from '../../parts/ProjectMark.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { artifactNews, fileAt, levelOf, load, one, programName } from '../../lib/artifacts.svelte.js';
  import { goToMessage } from '../../lib/chats.svelte.js';
  import { go, here, sift, to } from '../../lib/here.svelte.js';
  import { cameAt, known } from '../../lib/kept.svelte.js';
  import { when } from '../../lib/library.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { lang, w } from '../../words/index.js';
  import Look from './Look.svelte';

  let { id, back, onopen = () => {} } = $props();
  const t = w.artifacts, now = Date.now(), ago = (at) => when(at, now, lang);

  const path = $derived(one(id));
  let has = $state.raw(untrack(() => known(path)?.value ?? null)), trouble = $state(null), turn = 0;
  async function read() {
    const mine = ++turn;
    try { const answer = await ask(path); if (mine === turn) { has = answer; trouble = null; } }
    catch (e) { if (mine === turn) { trouble = e; if (e.status === 404) has = null; } }
  }
  $effect(() => { artifactNews(); untrack(read); });
  $effect(() => onBack(read));

  const a = $derived(has?.artifact), versions = $derived(has?.versions || []), level = $derived(a ? levelOf(a) : 'project');
  const waits = $derived(!!a?.asked && !a.stays);
  const at = (n) => versions.find((v) => v.n === Number(n));
  // What the owner is asked to give to everybody is what they look at then.
  const offered = $derived(a?.wants?.version || a?.version), asked = $derived(!!a?.wants && has.may.raise === 'gives');
  const v = $derived(at(here.asks.v) ?? at(asked ? offered : a?.version) ?? versions[0]), other = $derived(at(here.asks.beside));
  const program = (one_) => (one_.how === 'a2a' ? '' : programName({ id: one_.program, name: has.programs?.[one_.program] || one_.program }));
  const first = $derived(versions.at(-1)), came = $derived(first && (t.came[first.how] || t.came.tool));

  // What the person does with it. The answer holds the thing as it is then.
  let busy = $state(''), wrong = $state(''), sure = $state(false), how = $state(true), after = $state(''), root = $state();
  async function does(what, part, body, method = 'POST') {
    if (busy) return;
    busy = what; wrong = '';
    try {
      const answer = await ask(path + part, method, body);
      if (answer.gone || method === 'DELETE') { sure = false; go(back, { replace: true }); return; }
      if (answer.artifact.id !== id) { go(to('library', 'artifacts', answer.artifact.id, { of: 'mine' }), { replace: true }); return; } // it lies with the person now, under a name of its own there
      await read();
      after = what;
    } catch (e) { wrong = e.message; }
    busy = '';
  }
  let loads = $state(-1), unloaded = $state('');
  async function loadsIt(k, name) {
    if (loads >= 0) return;
    loads = k; unloaded = '';
    try { await load(fileAt(id, v.n, k), name); } catch (e) { unloaded = t.notLoaded(e.message); }
    loads = -1;
  }
  const keep = (whom) => does(whom, '/keep', { for: whom });
  const raise = (yes) => does(yes === false ? 'no' : 'raise', '/raise', { to: 'org', version: offered, ...(yes !== undefined && { yes }) });
  // The button that was pressed is gone: the keyboard goes to the place that says what is so now.
  $effect(() => { if (!after) return; after = ''; if (!document.activeElement || document.activeElement === document.body) root?.focus({ preventScroll: true }); });
</script>

{#snippet actions()}<Button quiet sign="back" href={back}>{t.back}</Button>{/snippet}
{#snippet choice(whom, words, full = false)}<Button {full} busy={busy === whom} disabled={!!busy && busy !== whom} onclick={() => keep(whom)}>{busy === whom ? t.stays.busy : words}</Button>{/snippet}
{#snippet pick(label, value, onchange, none)}
  <Pick {label} {value} {onchange}>{#if none}<option value="">{none}</option>{/if}{#each versions as o (o.n)}{#if !none || o.n !== v.n}<option value={String(o.n)}>{none ? `${t.version} ${o.n}` : t.versionIs(o.n, o.n === a.version)}</option>{/if}{/each}</Pick>
{/snippet}
{#snippet side(one_)}
  <section class="one" aria-label={t.versionIs(one_.n)}>
    {#if other}<p class="soft">{t.whose(one_.n, one_.from, ago(one_.at))}</p>{/if}
    <Look {id} v={one_} />
  </section>
{/snippet}

<Page title={a?.title || t.tabs.artifacts} {actions} data-testid="artifact">
  {#if !has && trouble?.status === 404}<Empty title={t.gone}>{t.goneWhy}{#snippet action()}<Button href={back}>{t.back}</Button>{/snippet}</Empty>
  {:else if !has && trouble}<Trouble title={t.oneFailed} why={trouble.message} onagain={read} />
  {:else if !has}<Waiting what={t.looking} rows={5} />
  {:else}
    <div class="artifact" tabindex="-1" bind:this={root}>
      <AsOf of={path} at={cameAt(path)} />
      <p class="made">{#if a.team}<span class="of"><ProjectMark name={a.team} />{projectName(a.team)}</span>{/if}<span>{t.made(v?.kind || a.kind, v?.from, v && program(v))}</span><time datetime={v?.at}>{ago(v?.at)}</time></p>

      {#if waits}
        <section class="ask" aria-labelledby="stays-{id}">
          <div><h2 id="stays-{id}">{t.stays.ask}</h2><p class="soft">{a.closed ? t.stays.askClosed(a.from) : t.stays.askWhy}</p></div>
          <div class="row">{#if has.may.order}{@render choice('project', t.stays.project, true)}{/if}{#if has.may.me}{@render choice('me', t.stays.me)}{/if}{@render choice('nobody', t.stays.nobody)}</div>
        </section>
      {:else if asked}
        <section class="ask">
          <p><b>{a.wants.version ? t.raise.newer(a.wants.version, a.version) : t.raise.wants(a.wants.by)}</b></p>
          <div class="row"><Button full busy={busy === 'raise'} onclick={() => raise(true)}>{a.wants.version ? t.raise.yesNewer(a.wants.version) : t.raise.yes}</Button><Button busy={busy === 'no'} onclick={() => raise(false)}>{t.raise.no}</Button></div>
        </section>
      {/if}
      {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}

      {#if v}
        <div class="row">
          {#if versions.length > 1}
            {@render pick(t.version, String(v.n), (n) => sift({ v: Number(n) === a.version && !asked ? '' : n, beside: n === here.asks.beside ? '' : here.asks.beside }))}
            {@render pick(t.beside, other && other.n !== v.n ? String(other.n) : '', (n) => sift({ beside: n }), t.besideNone)}
            {#if v.n !== a.version && has.may.order}<Button busy={busy === 'current'} onclick={() => does('current', '/current', { version: v.n })}>{t.makeNow(v.n)}</Button>{/if}
          {/if}
          {#if a.ticket}<Button sign="board" onclick={() => onopen(a.ticket, a.team)} label={t.ticket(a.ticket)}>#{a.ticket}</Button>{/if}
        </div>
        <div class="looks" class:two={other && other.n !== v.n}>{@render side(v)}{#if other && other.n !== v.n}{@render side(other)}{/if}</div>
        {#if v.says}<blockquote>{v.says}</blockquote>{/if}
      {/if}

      <div class="facts">
        <section>
          <h2>{t.files}</h2>
          <Rows>{#each v?.files || [] as f, k (f.name)}<Row title={f.name} more={t.size(f.size)}>{#snippet tail()}<Button sign="load" busy={loads === k} onclick={() => loadsIt(k, f.name)} label={t.loadIt(f.name)}>{t.load}</Button>{/snippet}</Row>{/each}</Rows>
          {#if unloaded}<p class="wrong" role="alert">{unloaded}</p>{/if}
        </section>
        <section>
          <h2>{t.used}</h2>
          {#if !has.used.length}<p class="soft">{t.usedNowhere}</p>{/if}
          <Rows>
            {#each has.used as u, i (i)}
              {#if u.kind === 'ticket'}<Row title={t.ticket(u.number)} onclick={() => onopen(u.number, u.team)} />
              {:else if u.kind === 'message'}<Row title={t.message(u.with)} more={ago(u.at)} onclick={() => goToMessage(u.with, u.id)} />
              {:else}<Row title={t.inRepository} more={u.where} href={u.link || undefined} target={u.link ? '_blank' : undefined} rel="noopener noreferrer" />{/if}
            {/each}
          </Rows>
        </section>
        {#if !waits}
          <section>
            <h2>{t.stays.title}</h2>
            <p>{level === 'mine' ? t.stays.mine : level === 'organization' ? t.stays.organization : t.sees.project}{#if level === 'project' && !a.where} {t.stays.here}{/if}</p>
            {#if a.where}<p>{t.stays.kept} {#if a.link}<a href={a.link} target="_blank" rel="noopener noreferrer">{a.where}</a>{:else}{a.where}{/if}</p>{/if}
            {#if a.wants && has.may.raise === 'asks'}<p class="soft">{a.wants.version ? t.raise.askedNewer(a.wants.version, a.version) : t.raise.asked}</p>{/if}
            <div class="row">
              {#if level === 'project' && !a.where && has.may.order}{@render choice('project', t.stays.toRepository)}{/if}
              {#if has.may.raise && !a.wants}<Button busy={busy === 'raise'} onclick={() => raise()}>{t.raise[has.may.raise]}</Button>{/if}
              {#if has.may.remove}<Button danger onclick={() => { wrong = ''; sure = true; }}>{t.remove}</Button>{/if}
            </div>
          </section>
        {/if}
      </div>

      {#if first}
        <Fold title={t.cameTitle} says={came[0]} open={how} onopen={(o) => (how = o)} level={2}>
          <ol class="came">
            {#each came.slice(1) as [head, text], i (i)}<li><b>{head}</b><p>{text}{#if !i && first.path} {t.camePath(first.path)}{/if}</p></li>{/each}
            {#if a}{@const lies = t.cameLies(a.last || versions[0].n)}<li><b>{lies[0]}</b><p>{lies[1]}</p></li>{/if}
            <li><b>{waits ? t.cameSees.mine : t.cameSees[level]}</b><p>{a.asked ? t.cameAsked : t.cameNot}</p></li>
          </ol>
        </Fold>
      {/if}
    </div>
  {/if}
</Page>

{#if sure}
  <Sheet title={t.removeSure} small onclose={() => (sure = false)}>
    <p>{t.removeWhy}</p>
    {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
    {#snippet actions()}<Button danger busy={busy === 'remove'} onclick={() => does('remove', '', undefined, 'DELETE')}>{t.removeYes}</Button><Button onclick={() => (sure = false)}>{t.removeNo}</Button>{/snippet}
  </Sheet>
{/if}

<style>
  .artifact { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s4); }
  .artifact:focus { outline: 0; } /* it only holds the place of the keyboard */
  h2 { font-size: var(--name); font-weight: var(--w-strong); }
  .made { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s1) var(--s2); color: var(--soft); }
  .of { display: inline-flex; align-items: center; gap: 0 var(--s2); }
  .made > :not(:last-child)::after { content: '\00a0·'; }
  .soft { color: var(--soft); }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); }
  .row:empty { display: none; }
  .ask { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s3) var(--s4); padding: var(--s4); border-radius: var(--round); background: var(--sun-wash); }
  .ask .soft { color: var(--ink); }
  .looks { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s4); }
  /* What stands above the two is not equally high, so they end at one line: the frames are. */
  @media (min-width: 900px) { .two { grid-template-columns: repeat(2, minmax(0, 1fr)); align-items: end; } }
  .one { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s2); align-content: start; }
  blockquote { margin: 0; padding-inline-start: var(--s4); border-inline-start: 3px solid var(--line); white-space: pre-line; overflow-wrap: anywhere; unicode-bidi: plaintext; }
  .facts { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(17rem, 100%), 1fr)); gap: var(--s5); }
  .facts section { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s2); align-content: start; overflow-wrap: anywhere; }
  .facts a { display: inline-block; padding-block: 12px; margin-block: -12px; color: inherit; text-underline-offset: 3px; }
  .came { display: grid; gap: var(--s3); margin: 0; padding-inline-start: 1.4em; }
  .came p { color: var(--soft); overflow-wrap: anywhere; }
  .came li::marker { color: var(--soft); }
  .wrong { font-weight: var(--w-strong); color: var(--red); overflow-wrap: anywhere; }
</style>
