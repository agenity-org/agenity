<!--
  Texts (docs/adr/0080): what the agents read before they work, each text whole. One opens beside the list: there a person writes it anew, for all projects
  or for one, and goes back to the one before. What would not be taken is said while they write.

    all       as the daemon says it (GET /api/v1/rules/texts)
    project   '' for all of them
    id        the one that is open
    may       this person may change it
    busy      a change is on its way
    no        why the last one was not taken
    does(path, method, body)   gives the new state, or null
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Fold from '../../parts/Fold.svelte';
  import Side from '../../parts/Side.svelte';
  import { go, to } from '../../lib/here.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { clockOf } from '../team/times.js';
  import { w } from '../../words/index.js';
  let { all, project = '', id = '', may = false, busy = false, no = '', does } = $props();
  const t = w.rules, x = t.text, AT = '/rules/texts';
  const one = $derived(all.texts.find((o) => o.id === id)), can = $derived(may && !(project && one?.all));

  // What is written and not saved yet stays while the page is open, also when another text is looked at meanwhile.
  let drafts = $state({}), before = $state(false);
  const key = $derived(`${project}/${id}`), draft = $derived(drafts[key] ?? one?.is ?? ''), edited = $derived(draft.trim() !== (one?.is ?? ''));
  const letters = $derived([...draft.trim()].length), lacks = $derived(one?.marks?.find((m) => m.must && !draft.includes(`{${m.name}}`)));
  const trouble = $derived(letters > one?.most ? x.long(letters, one.most) : edited && lacks && draft.trim() ? x.lacks(lacks.name, lacks.is) : '');
  $effect(() => { void key; before = false; });
  let house = $state(''), reads = $state(false);
  $effect(() => { if (id === 'everybody') ask('/runtime/global-md').then((got) => { house = got.body ?? ''; }, () => {}); }); // without it the text is there all the same
  async function save(e) {
    e.preventDefault();
    const mine = key;
    if (edited && !trouble && !busy && await does(AT, 'PUT', { text: id, body: draft.trim() })) delete drafts[mine];
  }
  async function back() {
    const mine = key;
    if (await does(`${AT}/back`, 'POST', { text: id })) delete drafts[mine];
  }
</script>

{#snippet who(one)}
  {#if project && one.all}{t.limit.everywhere}
  {:else if one.set}<b>{one.set.by || t.limit.somebody}</b>{one.set.at ? `, ${clockOf(one.set.at)}` : ''}
  {:else if one.above}{t.limit.above(one.above.by, one.above.at && clockOf(one.above.at))}
  {:else if !one.is}{x.nobody}
  {:else}{t.limit.shipped}{/if}
{/snippet}

<div>
  {#if no && !one}<p class="bad" role="alert">{no}</p>{/if}
  <ul data-testid="texts">
    {#each all.texts as one (one.id)}
      <li class:current={one.id === id}><a href={to('rules', 'texts', one.id)} aria-current={one.id === id ? 'true' : undefined}>{one.name}</a><span>{@render who(one)}</span></li>
    {/each}
  </ul>
  {#if !project}<p class="soft">{x.ofOne}</p>{/if}
</div>

{#if one}
  {#key key}
    <Side open title={one.name} kicker={project && one.all ? t.limit.everywhere : t.holds(project)} onclose={() => go(to('rules', 'texts'))}>
      <form onsubmit={save} data-testid="text">
        {#if no}<p class="bad" role="alert">{no}</p>{/if}
        <p class="soft">{one.who}</p>
        <Field label={x.text} {trouble} why={x.letters(letters, one.most)}>
          <textarea rows="16" value={draft} readonly={!can} placeholder={one.id === 'project' ? x.example : one.id === 'place' ? x.examplePlace : ''} oninput={(e) => { drafts[key] = e.currentTarget.value; }}></textarea>
        </Field>
        {#if can}
          <div class="do">
            <Button full={edited} disabled={!edited || !!trouble} {busy} type="submit" onclick={save}>{t.role.save}</Button>
            {#if edited}<Button onclick={() => { delete drafts[key]; }}>{x.undo}</Button>{/if}
            {#if one.set}<Button sign="reply" {busy} onclick={back}>{one.set.base ? x.back[project ? 'all' : 'shipped'] : x.back.none}</Button>{/if}
          </div>
        {/if}
        <p class="soft">{x.holds[one.id] ?? x.holds.ticket}</p>
        {#if one.marks?.length || one.limits?.length}
          <dl>
            {#each one.marks ?? [] as m (m.name)}<div><dt><code>{`{${m.name}}`}</code></dt><dd>{m.is}{#if m.must}. {x.must}{/if}</dd></div>{/each}
            {#each one.limits ?? [] as l (l.id)}<div><dt><code>{`{${l.id}}`}</code></dt><dd><a href={to('rules', 'limits')}>{l.name}</a>: {l.is}</dd></div>{/each}
          </dl>
        {/if}
        {#if one.adds}<p class="soft">{one.adds}</p>{/if}
        {#if one.now}<pre>{one.now}</pre>{/if}
        {#if one.beside?.installation}<p class="soft">{x.installation}</p><pre>{one.beside.installation}</pre>{/if}
        {#if one.beside?.tools?.length}<p class="soft">{x.tools(one.beside.tools)}</p>{/if}
      </form>
      {#if house && one.id === 'everybody'}<Fold title={x.house} says={x.houseAt} open={reads} onopen={(is) => { reads = is; }}><p class="soft">{x.houseWhy}</p><pre>{house}</pre></Fold>{/if}
      {#if one.set?.base}<Fold title={x.before[project ? 'all' : 'shipped']} open={before} onopen={(is) => { before = is; }}><pre>{one.set.base}</pre></Fold>{/if}
    </Side>
  {/key}
{/if}

<style>
  p { margin: 0; }
  ul { margin: 0; padding: 0; list-style: none; }
  li { position: relative; display: flex; align-items: center; justify-content: space-between; gap: var(--s3); min-height: 50px; padding: 0 var(--s3); border-block-end: 1px solid var(--line); }
  li span { color: var(--soft); font-size: var(--small); text-align: end; overflow-wrap: anywhere; }
  li b { color: var(--ink); }
  @media (hover: hover) { li:hover { background: var(--tint); } }
  .current { background: var(--tint); }
  li a { display: flex; align-items: center; min-height: var(--size-tap); color: inherit; font-weight: var(--w-strong); text-decoration: none; }
  li a::after { content: ''; position: absolute; inset: 0; }
  li a:focus-visible { outline: 0; }
  li a:focus-visible::after { outline: var(--size-ring) solid var(--ink); outline-offset: -2px; }
  ul + .soft { margin: var(--s3); }
  form { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s3); margin-block-end: var(--s3); }
  form > :global(.field) { margin-block-start: 0; }
  .bad { color: var(--red); font-weight: var(--w-strong); }
  .soft { color: var(--soft); font-size: var(--small); }
  .do { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); }
  dl { margin: 0; font-size: var(--small); }
  dl div { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 5fr); gap: var(--s3); padding: var(--s1) 0; border-block-end: 1px solid var(--line); }
  dd { margin: 0; color: var(--soft); overflow-wrap: anywhere; }
  dd a { color: var(--ink); }
  code { font-family: var(--code); overflow-wrap: anywhere; }
  pre { margin: 0; padding: var(--s3); border-radius: var(--round-s); background: var(--tint); font: inherit; font-size: var(--small); white-space: pre-wrap; overflow-wrap: anywhere; }
  @media (max-width: 719px) { li { padding-inline: 0; } }
</style>
