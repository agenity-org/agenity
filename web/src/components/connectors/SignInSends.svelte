<!--
  SignInSends: the service with which people sign in sends its users by itself (docs/adr/0084). One row of the sheet of its connector: the key for it is
  made here, read once, and ended. Only the first person sees it. It stands in a <dl>.

    about    how people sign in, GET /sign-in/about
    busy     what is being done now, '' for nothing
    does     (what, async () => {}) does one thing after which the page reads again, and says why it did not go
    onread   the page reads how it is
    onsaid   (words) what was done
-->
<script>
  import Button from '../../parts/Button.svelte';
  import AskFirst from '../ws/AskFirst.svelte';
  import { ask as call } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import { clockOf } from '../team/times.js';
  import CopyField from './CopyField.svelte';
  let { about, busy = '', does, onread, onsaid } = $props();
  const t = w.signin.sends, id = $props.id();
  const come = $derived(about.come);
  let key = $state(''), first = $state.raw(null);

  // stands is how it was when the question came up: a yes ends the key that was shown, and no newer one.
  const makes = (stands) => does('key', async () => { ({ key } = await call('/sign-in/push', 'POST', { stands })); await onread(); });
  const again = () => { const { service, stands } = about; first = { title: t.another, text: t.anotherWhy(service), yes: t.again, does: () => makes(stands) }; };
  const ends = () => {
    const { service, stands } = about;
    first = { title: t.ends(service), text: t.endsWhy(about.anybody && !come.brought), yes: t.end, does: () => does('key', async () => { await call('/sign-in/push', 'DELETE', { stands }); key = ''; await onread(); onsaid(t.ended(service)); }) };
  };
  const yes = () => { const it = first; first = null; it.does(); };
</script>

<dt id="{id}-sends">{t.title}</dt>
<dd data-testid="signs-in-sends">
  <div class="line" role="group" aria-labelledby="{id}-sends">
    <p>{!come.sends ? t.not : come.brought ? t.brings(clockOf(come.since), clockOf(come.heard)) : t.waits(clockOf(come.since))}</p>
    <div class="acts">
      {#if come.sends}<Button busy={busy === 'key'} onclick={again}>{t.again}</Button><Button danger busy={busy === 'key'} onclick={ends}>{t.end}</Button>
      {:else}<Button busy={busy === 'key'} onclick={() => makes(about.stands)}>{t.make}</Button>{/if}
    </div>
  </div>
  {#if come.sends}
    <CopyField label={t.address} value={come.at} />
    {#if key}
      <CopyField label={t.key} value={key} why={[t.once, come.hint].filter(Boolean).join(' ')} />
      <p class="seen"><Button onclick={() => { key = ''; }}>{t.entered}</Button></p>
    {/if}
  {/if}
</dd>

{#if first}<AskFirst title={first.title} text={first.text} yes={first.yes} danger onyes={yes} onno={() => { first = null; }} />{/if}

<style>
  dt { margin-top: var(--s2); color: var(--soft); font-size: var(--small); }
  dd { display: grid; gap: var(--s2); margin: 0; overflow-wrap: anywhere; }
  p { margin: 0; }
  .line { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); }
  .line p { flex: 1 1 12rem; }
  .acts { display: flex; gap: var(--s2); margin-inline-start: auto; }
  .seen { display: flex; justify-content: flex-end; }
</style>
