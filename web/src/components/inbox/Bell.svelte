<!--
  Bell: what opens behind the bell at the top. How much is in the Inbox, the first seven things that they want to be told of here, and the way to all of it.
  It is read when it opens.
-->
<script>
  import Button from '../../parts/Button.svelte';
  import MessageSign from '../../parts/MessageSign.svelte';
  import { inbox } from '../../lib/chats.svelte.js';
  import { to } from '../../lib/here.svelte.js';
  import { whenWas } from '../../lib/home.svelte.js';
  import { listAt, watchInbox } from '../../lib/inbox.svelte.js';
  import { w } from '../../words/index.js';
  const f = w.frame, t = w.inbox;
  let got = $state.raw(null), no = $state('');
  $effect(() => watchInbox(listAt({ on: 'bell' }), (is, why) => { if (is) got = is; no = why?.message ?? ''; }).end);
</script>

<div class="says"><h2>{f.inInbox(inbox().open)}</h2><a href={to('me', 'tell')}>{f.whenToTell}</a></div>
{#if got?.items.length}
  <ul role="list">
    {#each got.items.slice(0, 7) as i (i.id)}
      <li><a href={to('inbox', 'open', i.id)} class:unread={i.unread} data-testid="bell-row"><MessageSign kind={i.kind} />
        <span class="title">{i.title}{#if i.unread}<span class="heard">{t.unread}</span>{/if}</span><time datetime={i.at}>{whenWas(i.at)}</time></a></li>
    {/each}
  </ul>
{:else if !got && no}<p role="alert">{no}</p>{/if}
<p class="on"><Button href={to('inbox')}>{f.toInbox}</Button></p>

<style>
  .says { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 var(--s3); padding: var(--s1) var(--s2) var(--s2); }
  h2 { min-width: 0; font-size: var(--name); overflow-wrap: anywhere; }
  .says a { display: inline-flex; align-items: center; min-height: var(--size-tap); color: var(--ink); text-underline-offset: 3px; }
  ul { margin: 0; padding: 0; list-style: none; }
  li a { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: start; gap: var(--s3); min-height: var(--size-tap); padding: 10px; border-radius: var(--round); color: var(--ink); text-decoration: none; }
  @media (hover: hover) { li a:hover { background: var(--tint); } }
  .title { display: -webkit-box; overflow: hidden; -webkit-box-orient: vertical; -webkit-line-clamp: 3; line-clamp: 3; overflow-wrap: anywhere; }
  .unread .title { font-weight: var(--w-strong); }
  time { color: var(--soft); font-size: var(--small); }
  p { padding: var(--s2); }
</style>
