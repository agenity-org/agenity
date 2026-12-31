<!--
  RepoByAddress: a repository by its https address, without an account when it is
  public.

  The daemon looks at the address (POST /api/v1/repo-address). It answers with the
  address as git takes it and the stored account that reads it, or with a plain
  sentence and, where it knows it, the address that the person means.

  Props:
    selectedRepo: $bindable, { kind: 'address', token_id, full_name, clone_url }
    onselect(sel): callback when the repository can be had
    needsAccount: it counts only with a connected account
-->
<script>
  import { onDestroy, untrack } from 'svelte';
  import { NO_ANSWER } from '../../lib/answer.js';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import words from '../../words/setup.js';

  let { selectedRepo = $bindable(null), onselect, needsAccount = false } = $props();

  const w = words.address;
  let address = $state(untrack(() => selectedRepo?.clone_url || ''));
  let looking = $state(''); // the address that the daemon looks at now
  let error = $state('');
  let meant = $state('');

  // An answer counts only for what stands in the field, and while the card is open.
  function forget() {
    selectedRepo = null;
    looking = error = meant = '';
  }
  onDestroy(() => { looking = ''; });

  async function look(event) {
    event?.preventDefault();
    const asked = address.trim();
    if (!asked || looking === asked) return;
    forget();
    looking = asked;
    let ok = false;
    let answer = {};
    try {
      const r = await fetch('/api/v1/repo-address', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ address: asked }),
      });
      answer = await r.json();
      ok = r.ok;
    } catch {}
    if (looking !== asked) return;
    looking = '';
    if (!ok || !answer.address) {
      error = answer.error || NO_ANSWER;
      meant = answer.meant || '';
      return;
    }
    address = answer.address;
    selectedRepo = {
      kind: 'address',
      token_id: answer.provider_id || '',
      full_name: new URL(answer.address).pathname.replace(/^\/|\.git$/g, ''),
      clone_url: answer.address,
      default_branch: '',
    };
    onselect?.(selectedRepo);
  }

  function take() {
    address = meant;
    look();
  }
</script>

<form class="by-address" onsubmit={look}>
  <Field label={w.label} why={w.why} trouble={error}>
    <input type="text" inputmode="url" bind:value={address} oninput={forget} placeholder="https://github.com/owner/name" autocomplete="off" autocapitalize="off" spellcheck="false" />
  </Field>
  <div class="buttons">
    {#if meant}
      <Button full onclick={take}>{w.take(meant)}</Button>
    {:else if !selectedRepo}
      <Button type="submit" full disabled={!address.trim() || !!looking}>{looking ? w.looking : w.use}</Button>
    {/if}
  </div>
</form>
{#if selectedRepo}
  <p class="picked" role="status">{w.selected} <strong>{selectedRepo.full_name}</strong></p>
  <p class="hint">
    {selectedRepo.token_id ? w.withAccount : needsAccount ? w.needsAccount : w.without}
  </p>
{/if}

<style>
  .buttons { display: flex; margin-top: var(--s3); }
  .picked { margin: var(--s3) 0 var(--s1); color: var(--ink); overflow-wrap: anywhere; }
  .hint { color: var(--soft); font-size: var(--small); }
</style>
