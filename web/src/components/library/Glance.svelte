<!--
  Glance: how something looks that an agent made, as a small picture for the eye alone (docs/adr/0068). A picture was made small by the daemon; a page
  stands here in the frame that runs nothing, once it comes in sight; a table shows its first rows, a text how it begins. Where there is nothing to
  see stands its sign.

    a   an artifact with its `look`
-->
<script>
  import Icon from '../Icon.svelte';
  import WsPreview from '../ws/WsPreview.svelte';
  import { fetched, fileAt, near, pictureAt } from '../../lib/artifacts.svelte.js';
  let { a } = $props();
  const SIGN = { page: 'view', picture: 'look', document: 'text', table: 'costs', drawing: 'look' };
  const look = $derived(a.look || {}), is = $derived(look.is || '');
  /** How a text begins, without the signs of Markdown. */
  const words = $derived((look.words || '').replace(/^#{1,6} +/gm, '').replace(/^(\s*)[-*+] +/gm, '$1• ').replace(/\*\*|__|`/g, ''));
  let comes = $state(false), picture = $state('');
  // Read once: the list is asked again whenever something is new, and the page would be loaded again.
  const file = $derived({ id: '0', path: is === 'page' ? 'index.html' : 'index.svg' }), n = $derived(a.version), id = $derived(a.id), has = $derived(!!look.picture);
  $effect(() => {
    if (!has || !comes) return;
    let gone = false, at = '';
    fetched(pictureAt(id, n)).then((b) => { if (!gone) picture = at = URL.createObjectURL(b); }).catch(() => {}); // its sign stands there then
    return () => { gone = true; picture = ''; URL.revokeObjectURL(at); };
  });
</script>

<span class="glance" inert {@attach near(() => (comes = true))}>
  {#if picture}<img src={picture} alt="" decoding="async" />
  {:else if is}{#if comes}<span class:page={is === 'page'} class:drawing={is !== 'page'}>{#key n}<WsPreview address={(k) => fileAt(id, n, k)} {file} lying={[file]} bare />{/key}</span>{/if}
  {:else if look.rows?.length}
    <span class="table" style:--cells={Math.max(...look.rows.map((r) => r.length))}>{#each look.rows as row, i}{#each row as cell}<span class:first={!i}>{cell}</span>{/each}{#each { length: Math.max(0, Math.max(...look.rows.map((r) => r.length)) - row.length) }}<span></span>{/each}{/each}</span>
  {:else if words}<span class="text">{words}</span>
  {:else}<span class="sign"><Icon name={SIGN[a.kind] || 'text'} size={34} /></span>{/if}
</span>

<style>
  .glance { position: absolute; inset: 0; display: block; overflow: hidden; pointer-events: none; }
  img { width: 100%; height: 100%; object-fit: cover; object-position: top; }
  /* As wide as a page on a desk, and made small. */
  .page { position: absolute; top: 0; left: 0; width: 400%; height: 400%; transform: scale(0.25); transform-origin: 0 0; }
  .drawing { position: absolute; inset: 0; }
  .text { position: absolute; inset: var(--s3) var(--s3) 0; overflow: hidden; color: var(--soft); font-size: var(--tiny); line-height: 1.45; white-space: pre-line; overflow-wrap: anywhere; unicode-bidi: plaintext; }
  .table { position: absolute; inset: var(--s3) var(--s3) auto; display: grid; grid-template-columns: repeat(var(--cells), minmax(4.6em, 1fr)); border: 1px solid var(--line); border-radius: 6px; background: var(--ground); font-size: var(--tiny); overflow: hidden; }
  .table span { padding: 2px 6px; border-top: 1px solid var(--line); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-height: 1.3em; }
  .table .first { border-top: 0; font-weight: var(--w-strong); }
  .sign { position: absolute; inset: 0; display: grid; place-items: center; color: var(--soft); }
</style>
