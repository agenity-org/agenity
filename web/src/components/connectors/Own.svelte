<!--
  Own: a connector that a person brings: a service at an address that speaks the usual form of its kind, a repository or a folder with its file, or in
  words, and then an agent writes it. What it gives, what it
  may reach and what it asks for is shown first, then each of its services is called once, and then the person says yes.

    proposal   the ID of one that an agent has handed in
    asking     what Agenity is asked in the conversation, a text under Rules. The person reads it before they send it
    onread     the page reads the connectors again
    onadded    (id, words)
    onrefused  (words)
-->
<script>
  import { onMount, tick } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Icon from '../Icon.svelte';
  import Switch from '../../parts/Switch.svelte';
  import { BY_ADDRESS, filesOf, folderFor, hostOf, oneAt, talksWith } from '../../lib/connectors.js';
  import { go, to } from '../../lib/here.svelte.js';
  import { ITSELF } from '../../lib/itself.svelte.js';
  import { ask as call, setupChanged } from '../../lib/setup.js';
  import { draft } from '../../lib/written.svelte.js';
  import { w } from '../../words/index.js';
  import Sign from './Sign.svelte';
  import SignInThere from './SignInThere.svelte';
  let { proposal = '', asking = '{what}', onread = () => {}, onadded, onrefused = () => {} } = $props();
  const t = w.connectors, o = t.own, toItself = draft(`to ${ITSELF}`);
  let way = $state('service'), gives = $state(BY_ADDRESS[0]), name = $state(''), at = $state(''), address = $state(''), files = $state.raw(null), words = $state(''), busy = $state(''), no = $state('');
  let it = $state.raw(null), typed = $state({}), missing = $state(''), found = $state.raw(null), withKey = $state(false), head = $state(null);
  const c = $derived(it?.connector), asks = $derived(c?.asks ?? []), called = (kind) => t.kinds[kind]?.[0] ?? kind;
  const picture = $derived(it?.picture ? `data:${it.picture.type};base64,${it.picture.data}` : ''), fails = $derived(!!found?.some((one) => one.came === 'fails'));
  const door = $derived(found?.find((one) => one.there)?.there); // where the try has found that one signs in
  const noKey = (a) => a.id === door?.ask && a.with === 'fields' && !withKey; // and then nobody has to type one

  async function does(what, run) {
    if (busy) return;
    busy = what; no = '';
    try { await run(); } catch (why) { no = why.message; }
    busy = '';
  }
  const reads = (e) => {
    e.preventDefault();
    if (way === 'words') { toItself.value = asking.replace('{what}', () => words.trim()); go(to('agents', 'chat', ITSELF)); return; }
    does('read', async () => shows(way === 'service' ? { files: folderFor(gives, name.trim(), at.trim()) } : way === 'folder' ? { files: await filesOf(files) } : { address }));
  };
  async function shows(what) {
    const got = await call('/connectors/read', 'POST', what);
    typed = Object.fromEntries((got.connector.asks ?? []).map((a) => [a.id, Object.fromEntries((a.fields ?? []).map((f) => [f.id, '']))]));
    found = null; missing = ''; added = ''; withKey = false;
    it = got;
    await tick();
    head?.focus();
  }
  onMount(() => { if (proposal) does('read', () => shows({ proposal })); });
  /** What is still empty, by the account and the field. */
  const empty = () => asks.filter((a) => !a.signs_in).flatMap((a) => (a.fields ?? []).filter((f) => !f.optional && !typed[a.id][f.id].trim()).map((f) => `${a.id}/${f.id}`))[0] ?? '';
  // A new version goes on with the accounts that are there, so nothing has to be typed for it.
  const asked = () => { missing = it.before ? '' : empty(); return { sum: it.sum, accounts: typed }; };
  const tries = () => { const all = asked(); if (!missing) does('try', async () => { found = null; const got = await call('/connectors/trial', 'POST', all); withKey = Object.values(typed).some((fields) => Object.values(fields).some((one) => one.trim())); found = got.found; it = { ...it, connector: got.connector }; }); };
  let added = ''; // the yes counts once, also when the sign-in after it did not begin
  async function addsOnce() { if (!added) { added = (await call('/connectors', 'POST', asked())).id; await onread(); setupChanged(); } return added; }
  const adds = () => { asked(); if (!missing) does('add', async () => { const name = c.name; onadded(await addsOnce(), o.added(name)); }); };
  const refuses = () => does('refuse', async () => { await call(`/connectors/${proposal}`, 'DELETE'); await onread(); onrefused(o.refused(c.name)); });
  const full = $derived(way === 'service' ? !!name.trim() && !!at.trim() : way === 'address' ? !!address.trim() : way === 'folder' ? !!files?.length : !!words.trim());
</script>

{#if !it}
  <form onsubmit={reads}>
    <Switch label={o.way} options={Object.entries(o.ways).map(([id, label]) => ({ id, label }))} bind:value={way} onchange={() => { no = ''; }} />
    {#if way === 'service'}
      <Field label={o.service.gives}><select bind:value={gives}>{#each BY_ADDRESS as kind (kind)}<option value={kind}>{o.service.kinds[kind]}</option>{/each}</select></Field>
      <Field label={o.service.name}><input type="text" bind:value={name} maxlength="40" placeholder={o.service.nameHint} autocomplete="off" /></Field>
      <Field label={o.service.address} code><input type="url" bind:value={at} placeholder={o.service.hints[gives]} autocomplete="off" autocapitalize="off" spellcheck="false" /></Field>
    {:else if way === 'address'}<Field label={o.address} why={o.addressWhy} code><input type="url" bind:value={address} placeholder={o.addressHint} autocomplete="off" autocapitalize="off" spellcheck="false" /></Field>
    {:else if way === 'folder'}<Field label={o.folder} why={files?.length ? o.chosen(files.length) : o.folderWhy}><input type="file" webkitdirectory multiple onchange={(e) => { files = e.currentTarget.files; }} /></Field>
    {:else}<Field label={o.words} why={o.wordsWhy}><textarea rows="4" bind:value={words} placeholder={o.wordsHint}></textarea></Field>{/if}
    <div class="does"><Button full type="submit" disabled={!full} busy={busy === 'read'}>{way === 'words' ? o.tell : busy === 'read' ? o.reading : way === 'service' ? o.service.go : o.read}</Button></div>
  </form>
{:else}
  <div class="head"><Sign {c} src={picture} size={44} /><p><b bind:this={head} tabindex="-1">{c.name}{c.release ? ` ${c.release}` : ''}</b><small>{c.about}</small></p></div>
  {#if c.page}<p><Button quiet sign="out" href={c.page} target="_blank" rel="noopener">{o.page(hostOf(c.page))}</Button></p>{/if}
  {#if it.before}<p class="soft">{it.before.same ? o.same : it.before.release ? o.before(it.before.release) : o.beforeBare}</p>{/if}
  {#if it.more?.length}<h3>{o.isNew}</h3><ul class="strong" data-testid="own-new">{#each it.more as one (one)}<li>{one}</li>{/each}</ul>{/if}
  {#if it.gone?.length}<h3>{o.isGone}</h3><ul data-testid="own-gone">{#each it.gone as one (one)}<li>{one}</li>{/each}</ul>{/if}
  <h3>{o.gives}</h3>
  <ul data-testid="own-gives">
    {#each c.gives as g (g.kind + g.id)}
      {@const is = found?.find((one) => one.kind === g.kind && one.id === g.id)}
      <li class={is?.came}><Icon name={is ? (is.came === 'works' ? 'check' : 'info') : 'next'} size={18} /><span><b>{called(g.kind)}{#if is}{' '}{t.came[is.came]}{/if}</b><small>{is?.says || [g.name === c.name ? t.kinds[g.kind]?.[1] : g.name, asks.length > 1 && g.ask && o.works(asks.find((a) => a.id === g.ask)?.name)].filter(Boolean).join(', ')}</small>{#if is?.link}<Button quiet sign="out" href={is.link} target="_blank" rel="noopener">{t.solve}</Button>{/if}</span></li>
    {/each}
  </ul>
  <h3>{o.talks}</h3>
  <p class="code" data-testid="own-talks">{talksWith(c).join(', ') || o.talksNobody}</p>
  {#if c.does?.length}<h3>{o.does}</h3><ul data-testid="own-does">{#each c.does as one (one)}<li>{one}</li>{/each}</ul>{/if}
  <h3>{o.asksFor}</h3>
  {#each asks as a (a.id)}
    {#if !a.implied}<p class="soft">{a.name}</p>{/if}
    {#if a.with === 'fields' && !a.signs_in && !noKey(a)}
      {#each a.fields ?? [] as f (f.id)}
        <Field label={f.optional ? t.account.optional(f.name) : f.name} why={f.hint} trouble={missing === `${a.id}/${f.id}` ? t.account.missing(f.name) : ''} code>
          <input type={f.secret ? 'password' : 'text'} bind:value={typed[a.id][f.id]} autocomplete="off" autocapitalize="off" spellcheck="false" />
        </Field>
      {/each}
    {:else if !door}<p>{a.implied ? w.there.later : o.asksLater}</p>{/if}
    {#if a.get_key}<p class="key"><Button quiet sign="out" href={a.get_key} target="_blank" rel="noopener">{t.account.getKey(hostOf(a.get_key))}</Button></p>{/if}
  {:else}<p>{o.asksNothing}</p>{/each}
  {#each door ? [door] : [] as d (d.door)}<div class="there"><SignInThere {c} ask={d.ask} door={d} before={addsOnce} onkey={asks.some(noKey) ? () => { withKey = true; } : null} /></div>{/each}
  <div class="does">
    <Button full={!found} busy={busy === 'try'} onclick={tries}>{busy === 'try' ? t.tries : t.try}</Button>
    {#if found}<Button full={!door} quiet={!!door} busy={busy === 'add'} onclick={adds}>{door && !withKey ? o.alone : fails ? o.anyway : it.before ? o.update : o.add}</Button>{/if}
    {#if proposal}<Button quiet danger busy={busy === 'refuse'} onclick={refuses}>{o.refuse}</Button>{:else}<Button quiet onclick={() => { it = found = null; no = ''; }}>{o.another}</Button>{/if}
  </div>
{/if}
{#if no}<p class="bad" role="alert">{no}</p>{/if}

<style>
  form { display: grid; gap: var(--s4); }
  .does { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); margin-top: var(--s4); }
  form .does { margin-top: 0; }
  .head { display: flex; align-items: center; gap: var(--s3); margin-bottom: var(--s3); }
  .head p { min-width: 0; }
  .head b { font-size: 1.125rem; outline: 0; }
  small { display: block; color: var(--soft); font-size: var(--small); font-weight: var(--w-text); }
  h3 { margin-block: var(--s4) var(--s1); font-size: 1rem; }
  ul { margin: 0; padding: 0; list-style: none; }
  li { display: flex; gap: var(--s2); padding-block: var(--s1); }
  li span { min-width: 0; overflow-wrap: anywhere; }
  li > :global(svg) { flex: none; margin-top: 2px; }
  .works > :global(svg) { color: var(--good); }
  .fails > :global(svg) { color: var(--red); }
  .strong { font-weight: var(--w-strong); }
  .soft { margin-top: var(--s2); color: var(--soft); font-size: var(--small); }
  .there { margin-top: var(--s4); }
  .key { margin-top: var(--s3); }
  .code { font-family: var(--code); font-size: var(--small); overflow-wrap: anywhere; }
  .bad { margin-top: var(--s3); color: var(--red); font-weight: var(--w-strong); }
</style>
