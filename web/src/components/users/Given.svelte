<!--
  Given: all that is given to a user, to an address that somebody will sign in with, or to a group: a line for each, and one more. What a user has by
  a group stands with it, and is changed there.

    all       as the daemon says it (GET /api/v1/access)
    kind, who whose it is: 'person', 'mail' or 'group', and its ID
    self      it is the one who looks: they can give away what they have, and nothing more
    first     this Agenity belongs to them
    may       one may change things here now
    no, does(path, method, body, at)   see Users.svelte
-->
<script>
  import { tick } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import { here, to } from '../../lib/here.svelte.js';
  import { people } from '../../lib/people.svelte.js';
  import { w } from '../../words/index.js';
  import { begins, giveIn, givenTo, givesAll, hasAll, mayGive, saysRight } from './given.js';
  import Right from './Right.svelte';
  import Wrong from './Wrong.svelte';
  let { all, kind, who, self = false, first = false, may = false, busy = false, no = null, does } = $props();
  const t = w.users, AT = '/access/grants', id = $props.id();
  const mine = $derived(givenTo(all, kind, who)), byGroup = $derived(hasAll(all, kind, who).filter((one) => one.group)), hidden = $derived(all.elsewhere?.[who] ?? 0);
  const adds = $derived(may && !self && !first && (givesAll(all) || giveIn(all).length > 0)), gives = (one) => may && !self && !first && mayGive(all, one);

  let box = $state(), draft = $state.raw(null);
  /** The line is another one then, and the keyboard stays where it was. */
  const stays = (where) => tick().then(() => { if (document.activeElement === document.body) (box?.querySelector(where) ?? box?.querySelector('[data-adds]'))?.focus({ preventScroll: true }); });
  async function change(one, next, n) {
    const got = await does(AT, 'POST', { kind, who, ...next, until: next.until || undefined, instead: one.id }, 'given');
    if (got) stays(`[data-right="${got.id}"] [data-n="${n}"]`);
    return !!got;
  }
  async function give() {
    if (await does(AT, 'POST', { kind, who, ...draft, until: draft.until || undefined }, 'given')) { draft = null; stays('[data-adds]'); }
  }
  async function take(one) { if (await does(`${AT}/${encodeURIComponent(one.id)}`, 'DELETE', undefined, 'given')) stays('[data-adds]'); }
</script>

<section aria-labelledby={id} bind:this={box} data-testid="given">
  <h3 {id}>{t.given}</h3>
  {#if first}<p class="soft">{self ? t.first1You : t.first1}</p>{/if}
  <div class="rights">
    {#each mine as one (one.id)}
      {#if gives(one)}<Right {all} is={one} data-right={one.id} onpick={(next, n) => change(one, next, n)} onremove={() => take(one)} />
      {:else}<p class="line"><span>{saysRight(all, one)}</span>{#if may && self}<Button sign="close" label={t.take(saysRight(all, one))} {busy} onclick={() => take(one)} />{/if}</p>{/if}
      {#if one.not_for}<p class="soft">{one.not_for === people().me?.id ? t.notForYou : t.notFor(one.by)}</p>{/if}
    {/each}
    {#each byGroup as one (one.id)}<p class="line"><span>{t.by(saysRight(all, one))} <a href={to('users', 'groups', one.group.id)}>{one.group.name}</a></span></p>{/each}
    {#if hidden}<p class="soft">{t.hidden(hidden)}</p>{:else if !mine.length && !byGroup.length && !draft && !first}<p class="soft">{t.nothing}</p>{/if}
    {#if draft}
      <Right {all} is={draft} onpick={(next) => { draft = next; return true; }} onremove={() => { draft = null; stays('[data-adds]'); }} />
      <div class="acts"><Button full {busy} onclick={give}>{t.give}</Button></div>
    {/if}
  </div>
  <Wrong {no} at="given" />
  {#if adds && !draft}<div class="acts"><Button sign="plus" data-adds onclick={() => { draft = begins(all, here.project); stays('[data-n="role"]'); }}>{mine.length ? t.another : t.first}</Button></div>{/if}
  {#if self && !first && may}<p class="soft">{t.ownSelf}</p>{/if}
</section>

<style>
  section { container: rights / inline-size; }
  h3 { margin: 0 0 var(--s2); font-size: 1.0625rem; }
  .rights { display: grid; gap: var(--s2); }
  p { margin: 0; }
  .line { display: flex; align-items: center; justify-content: space-between; gap: var(--s2); min-height: var(--size-tap); border-block-end: 1px solid var(--line); overflow-wrap: anywhere; }
  .line span { min-width: 0; }
  a { display: inline-flex; align-items: center; min-height: var(--size-tap); color: inherit; text-underline-offset: 3px; }
  .soft { color: var(--soft); font-size: var(--small); }
  .acts { margin-block-start: var(--s2); }
</style>
