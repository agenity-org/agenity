<!--
  InRow: one thing in the list of the Inbox. What is new to the person is bold and has a dot. It says what it wants of them, from whom it is, what
  stands still until they answer, and by when it is needed. What they have asked says who has it, since when, and the answer below it.

    i         as GET /api/v1/inbox says it. `over`: it was answered a moment ago and stands here still
    tab       open, asked or done
    href      where it opens
    current   it is open
    named     the name of its project stands there: the page shows all of them
-->
<script>
  import Icon from '../Icon.svelte';
  import MessageSign from '../../parts/MessageSign.svelte';
  import ProjectMark from '../../parts/ProjectMark.svelte';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { inOneLine, whenWas } from '../../lib/home.svelte.js';
  import { whenIs } from '../../lib/inbox.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { w } from '../../words/index.js';
  let { i, tab = 'open', href = '', current = false, named = false } = $props();
  const t = w.inbox;
  const asked = $derived(tab === 'asked'), ends = $derived(tab === 'done');
  const kind = $derived(w.parts.messages[i.kind]);
  const due = $derived(!asked && !ends && i.due ? new Date(i.due) : null), late = $derived(!!due && due < Date.now());
  const soon = $derived(!!due && !late && due.getTime() - Date.now() < 864e5);
  const time = $derived(i.later && i.group === 'later' ? t.again(whenIs(i.later)) : due ? (late ? t.overdue(whenIs(i.due)) : t.until(whenIs(i.due)))
    : asked && i.answer ? t.answered(whenWas(i.answer.at)) : asked && i.about ? t.about(whenIs(i.about)) : whenWas((ends && i.ended) || i.at));
  // What they have asked and nobody has answered yet: who has it, and what they do.
  const stands = $derived(i.state === 'gone' ? t.noAnswer : i.on ? t.worksOn(t.ticket(i.on.ticket), i.on.title) : i.step ? inOneLine(i.step, 140) : i.got ? t.got(calledOf(i.to), whenWas(i.got)) : t.notGot(calledOf(i.to)));
  // What one reads second: the answer, or how it stands. It opens with the whole of it.
  const second = $derived(asked ? (i.answer ? inOneLine(i.answer.text, 160) : stands) : !i.says ? '' : i.kind === 'answer' ? inOneLine(i.says, 160) : inOneLine(t.youSaid(i.says), 170));
</script>

<li>
  <a {href} aria-current={current ? 'true' : undefined} class:unread={i.unread && !ends} class:over={i.over === true} data-testid="in-row" data-kind={i.kind}>
    <span class="dot" class:is={i.unread && !ends}>{#if i.unread && !ends}<span class="heard">{t.unread}</span>{/if}</span>
    {#if asked}<span class="sign" class:done={i.answer}><Icon name={i.answer ? 'check' : 'calendar'} size={22} /></span>{:else}<span class="sign"><MessageSign kind={i.kind} /></span>{/if}
    <span class="says">
      <span class="title" title={i.title}>{i.title}</span>
      <span class="who">
        {#if !asked}<span>{kind}</span>{/if}
        {#if named && i.project}<span class="project"><ProjectMark name={i.project} />{projectName(i.project)}</span>{/if}
        <span>{asked ? t.to(calledOf(i.to)) : i.from === 'you' ? '' : calledOf(i.from)}</span>
        {#if i.ticket}<span>{t.ticket(i.ticket)}</span>{/if}
        {#if asked && i.answer}<span class:fresh={i.answer.unread}>{i.answer.unread ? t.notRead : t.wasRead}</span>{/if}
        {#if second}<span class="second" class:fresh={asked && i.answer?.unread} title={second}>{second}</span>{/if}
      </span>
    </span>
    {#if i.group === 'waits' && i.over !== true && (i.holds || i.over === 'acp')}<span class="holds">{i.holds ? t.holds(i.holds.tickets) : t.programWaits}</span>{/if}
    <time class:late class:soon class:good={asked && i.answer} datetime={i.due || i.at}>{time}</time>
  </a>
</li>

<style>
  li { container-type: inline-size; border-block-end: 1px solid var(--line); }
  a { display: grid; grid-template-columns: 10px 32px minmax(0, 1fr) 8rem 11rem; align-items: center; gap: 2px var(--s3); box-sizing: border-box; min-height: 52px; padding: var(--s1) var(--s2); color: var(--ink); text-decoration: none; }
  @media (hover: hover) { a:hover { background: var(--tint); } }
  a[aria-current] { background: var(--sun-wash); }
  a:focus-visible { outline-offset: -3px; }
  .dot { width: 10px; height: 10px; border-radius: 50%; }
  .dot.is { background: var(--sun); }
  .sign { display: grid; place-items: center; min-height: 24px; color: var(--soft); }
  .sign.done { color: var(--good); }
  .says { display: grid; gap: 2px; min-width: 0; }
  .title, .second { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .unread .title { font-weight: var(--w-strong); }
  .over .title { color: var(--soft); }
  .who { display: flex; align-items: center; gap: 0 var(--s3); color: var(--soft); font-size: var(--small); white-space: nowrap; }
  .who > span:empty { display: none; }
  .who > .second { min-width: 0; }
  .who .fresh { color: var(--ink); font-weight: var(--w-strong); }
  .project { display: inline-flex; align-items: center; gap: 6px; }
  .holds { grid-area: 1 / 4; color: var(--red); font-size: var(--small); font-weight: var(--w-strong); line-height: 24px; }
  time { grid-area: 1 / 5; color: var(--soft); font-size: var(--small); line-height: 24px; text-align: end; }
  time.soon { color: var(--warn); font-weight: var(--w-strong); }
  time.late { color: var(--red); font-weight: var(--w-strong); }
  time.good { color: var(--good); }
  @container (max-width: 760px) { a { grid-template-columns: 10px 32px minmax(0, 1fr) auto; } .holds { grid-area: 2 / 3; line-height: inherit; } time { grid-area: 1 / 4 / 3; max-width: 12rem; } }
  /* On a phone the title has the whole width, and when it came stands below it. */
  @container (max-width: 560px) {
    a { gap: 2px var(--s2); padding-inline: 0; }
    .dot, .sign { grid-row: 1 / 3; }
    .says { display: contents; }
    .title { grid-area: 1 / 3 / 2 / 5; }
    .who { grid-area: 2 / 3; min-width: 0; overflow: hidden; }
    .holds { grid-area: 3 / 3; }
    time { grid-area: 2 / 4; max-width: none; line-height: inherit; white-space: nowrap; }
  }
</style>
