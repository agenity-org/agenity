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

  let { selectedRepo = $bindable(null), onselect, needsAccount = false } = $props();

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
  <label for="repo-address">Address of the repository</label>
  <input
    id="repo-address"
    type="text"
    inputmode="url"
    bind:value={address}
    oninput={forget}
    placeholder="https://github.com/owner/name"
    autocomplete="off"
    autocapitalize="off"
    spellcheck="false"
  />
  <p class="hint">Copy it from the address line of your browser. A public repository needs no account.</p>
  {#if error}
    <p class="connect-error" role="alert">⚠ {error}</p>
  {/if}
  <div class="buttons">
    {#if meant}
      <button type="button" class="primary" onclick={take}>Take {meant}</button>
    {:else if !selectedRepo}
      <button type="submit" class="primary" disabled={!address.trim() || !!looking}>{looking ? 'Looking…' : 'Use this address'}</button>
    {/if}
  </div>
</form>
{#if selectedRepo}
  <p class="picked" role="status">Selected: <strong>{selectedRepo.full_name}</strong></p>
  <p class="hint">
    {#if selectedRepo.token_id}
      Your connected account is used for it.
    {:else if needsAccount}
      No account on this server is connected, and your agents could not keep their work there. Connect one first, under “Git accounts”.
    {:else}
      It is used without an account. To push changes, choose the service above and connect your account.
      Commits carry the name “Agenity” if you have not set one of your own. Tell the agent if you want another name.
    {/if}
  </p>
{/if}

<style>
  .by-address { display: flex; flex-direction: column; gap: 0.35rem; }
  label { color: var(--fg-muted, #888); font-size: 0.82rem; }
  input { padding: 0.4rem 0.55rem; border-radius: 4px; border: 1px solid var(--border, #2a2a2a); background: var(--bg, #0a0a0a); color: var(--fg, #f5f5f5); font: inherit; }
  .hint { margin: 0; color: var(--fg-muted, #888); font-size: 0.85rem; }
  .connect-error {
    margin: 0; padding: 0.45rem 0.7rem;
    background: color-mix(in srgb, var(--danger, #e74c3c) 10%, transparent); border: 1px solid color-mix(in srgb, var(--danger, #e74c3c) 35%, transparent);
    border-radius: 4px; color: var(--danger, #e74c3c); font-size: 0.85rem;
  }
  .buttons { display: flex; }
  .primary { background: var(--accent-2, #87ceeb); border: 0; color: var(--bg-elevated, #0a0a0a); padding: 0.45rem 0.95rem; border-radius: 4px; cursor: pointer; font-weight: 600; text-align: left; overflow-wrap: anywhere; }
  .primary:disabled { background: var(--border, #2a2a2a); color: var(--fg-muted, #888); cursor: not-allowed; }
  .picked { margin: 0.65rem 0 0.35rem 0; color: var(--fg, #fff); font-size: 0.88rem; }
  .picked strong { color: var(--accent-2, #87ceeb); }
</style>
