<!--
  Files: what one can read in the repository of a project, the newest change first, and what lies there and nobody can read here (docs/adr/0068).

    team     the project
    stands   what was read, as one word: another one, and the list is asked again
    onopen   (id) opens one
-->
<script>
  import { untrack } from 'svelte';
  import Icon from '../Icon.svelte';
  import Button from '../../parts/Button.svelte';
  import Find from '../../parts/Find.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { here, sift } from '../../lib/here.svelte.js';
  import { about, called, when } from '../../lib/library.js';
  import { known } from '../../lib/kept.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { lang, w } from '../../words/index.js';
  let { team, stands = '', onopen = () => {} } = $props();
  const t = w.artifacts, ONE = 30, SIGN = { decision: 'approve', lesson: 'info', rule: 'role', text: 'text' };

  const q = $derived(here.asks.q), kind = $derived(here.asks.kind);
  let most = $state(ONE);
  const path = $derived(about(team, 'files', { q, kind, limit: most }));
  let has = $state.raw(untrack(() => known(path)?.value ?? null)), trouble = $state(''), gets = $state(false), turn = 0;
  async function read() {
    const mine = ++turn;
    gets = true;
    try { const answer = await ask(path); if (mine === turn) { has = answer; trouble = ''; } }
    catch (e) { if (mine === turn) trouble = e.message; }
    if (mine === turn) gets = false;
  }
  $effect(() => { void path; void stands; untrack(read); });
  const kinds = $derived(has && (has.kinds.length > 1 || kind) ? [{ label: t.kindLabel, value: kind, options: [{ id: '', label: t.everyKind }, ...has.kinds.map((k) => ({ id: k, label: k === 'unread' ? t.unread : w.library.kind(k) }))], onchange: (k) => { most = ONE; sift({ kind: k }); } }] : []);
  const lies = (f) => (/^file:([^@#]+)/.exec(f.id)?.[1] ?? '');
</script>

<section data-testid="library-files" aria-busy={gets && !!has}>
  <h2>{t.filesTitle}</h2>
  {#if !has && trouble}<Trouble title={t.filesFailed} why={trouble} onagain={read} />
  {:else if !has}<Waiting what={t.filesLooking} rows={4} />
  {:else}
    {#if q || kinds.length || has.total > 8}<div class="find"><Find value={q} label={t.filesFind} onfind={(text) => { most = ONE; sift({ q: text }); }} lists={kinds} /></div>{/if}
    <Rows label={t.filesTitle}>
      {#each has.files as f (f.id)}<Row title={called(f)} more={[w.library.kind(f.kind), lies(f), when(f.when, Date.now(), lang)].filter(Boolean).join(' · ')} onclick={() => onopen(f.id)}>{#snippet lead()}<Icon name={SIGN[f.kind] || 'text'} size={20} />{/snippet}</Row>{/each}
    </Rows>
    {#if !has.files.length}<p class="soft">{q || kind ? t.filesNone : t.filesEmpty}</p>{/if}
    {#if trouble}<p class="soft" role="alert">{trouble}</p>{/if}
    {#if has.total > has.files.length && most < 200}<Button busy={gets} onclick={() => (most = Math.min(200, most * 2))}>{t.more}</Button>{/if}
  {/if}
</section>

<style>
  section { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s3); justify-items: start; margin-top: var(--s5); }
  section > :global(*) { width: 100%; box-sizing: border-box; }
  section > :global(button) { width: auto; }
  .soft { color: var(--soft); }
</style>
