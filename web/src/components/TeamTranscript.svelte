<!--
  TeamTranscript: the team room. What the agents of a team write each other, beside what a person writes there. A person's
  conversation with one agent is the Chat.

    known, sessions   the lists that the page keeps up to date anyway
    team              the one that the address of the page names
    onteam            (name): the person chose another one here
    only              just the messages that name this ticket, until onall()
    bare              the page has a head of its own, and its filter says which team and whose messages (here.asks.from)
    above             a snippet above the messages
-->
<script>
  import { notAnswered, timesHere } from '../lib/agentHalt.js';
  import { onMount, untrack } from 'svelte';
  import Face from './chat/Face.svelte';
  import Button from '../parts/Button.svelte';
  import Empty from '../parts/Empty.svelte';
  import Pick from '../parts/Pick.svelte';
  import SayBox from '../parts/SayBox.svelte';
  import { ticketLink } from '../frame/does.svelte.js';
  import { dayOf } from '../lib/day.js';
  import { offers } from '../lib/filter.svelte.js';
  import { here } from '../lib/here.svelte.js';
  import { projectName } from '../lib/project.svelte.js';
  import { mayIn } from '../lib/rights.svelte.js';
  import TakeOver from './project/TakeOver.svelte';
  import { w } from '../words/index.js';
  import { calledOf, chatOf } from '../lib/chats.svelte.js';
  import { answeredAt, draft, goingFrom, idAt, writer } from '../lib/written.svelte.js';

  let { team = '', known = [], sessions = [], onteam = () => {}, only = 0, onall = () => {}, bare = false, above } = $props();

  const r = w.room;
  // Without a team in the address it opens on the one that the person chose last, kept in this browser.
  const LAST_TEAM = 'ws-talk-team';
  let chosen = team;
  if (!team) try { chosen = localStorage.getItem(LAST_TEAM) || ''; } catch {}
  let selectedScope = $state(chosen || 'default');
  let teams = $state([]);            // their names
  let transcript = $state({ scope: '', channel: null, messages: [] });
  const place = () => `room ${selectedScope}`, typed = draft(place); // what they began to write in this room
  let composeError = $state('');
  let refused = $state([]);          // the agents that did not get it: { agent, says, take_over }
  const comments = $derived(!mayIn(selectedScope, 'work.order')); // they look at this project: what they write gives nobody work
  let old = $state(false);           // it could not be read again
  let messagesEl = $state(null);
  let composeEl = $state(null);
  let newestSeen = '';               // id of the newest message on the page
  let membersSeen = '';
  let userScrolledUp = $state(false);
  let expanded = $state({});         // {msgId: bool} for show-more bodies

  // The list of names that opens at an @.
  let mentionOpen = $state(false);
  let mentionQuery = $state('');     // text after the @ up to the caret
  let mentionStart = $state(-1);     // index in typed.value of the '@'
  let mentionIndex = $state(0);      // highlighted item index
  let leadTargets = $state({});      // { teamName: leadHandle } populated lazily

  const id = $props.id();

  const API = '/api/v1';

  // teamsAre takes the list of teams. A team that is gone is not offered any
  // more; Talk then goes to the first team with agents in it. It does so too
  // while the person has chosen nothing and the team on the page is empty,
  // but never away from a text that is being written.
  function teamsAre(names) {
    if (!names.length) return;
    // An agent can be in a team that nobody made, as in "default".
    names = [...new Set([...names, ...sessions.map((s) => s.team).filter(Boolean)])];
    if (names.join('\n') !== teams.join('\n')) teams = names;
    const has = (n) => sessions.some((s) => s.team === n);
    const here = names.includes(selectedScope);
    if (here && (chosen || typed.value || has(selectedScope))) return;
    if (!here) chosen = '';
    const next = [...names.filter((n) => n !== 'default'), 'default'].find((n) => names.includes(n) && has(n));
    if (next || !here) selectedScope = next || names[0];
  }
  $effect(() => {
    const names = (known || []).map((t) => t.name || t);
    sessions;
    untrack(() => teamsAre(names));
  });

  function choose(name) {
    chosen = name;
    try { localStorage.setItem(LAST_TEAM, name); } catch {}
    onteam(name);
  }
  $effect(() => { if (team) untrack(() => { if (team !== selectedScope) { chosen = team; selectedScope = team; } }); });

  async function refresh() {
    try {
      const scope = selectedScope;
      let merged = { scope, channel: { name: scope, members: [] }, messages: [] };
      const r = await fetch(`${API}/teams/${encodeURIComponent(scope)}/messages`);
      if (scope !== selectedScope) return; // the person went on to another team
      if (r.ok) {
        const text = await r.text();
        if (scope !== selectedScope) return;
        try {
          const j = JSON.parse(text);
          (j.messages || []).forEach(m => merged.messages.push({ ...m, team: scope }));
          if (j.channel) merged.channel = j.channel;
        } catch {}
      }
      const newest = merged.messages.at(-1)?.id || '';
      const grew = newest !== newestSeen;
      transcript = merged;
      newestSeen = newest;
      const members = [scope, ...(merged.channel?.members || [])].join('\n');
      if (members !== membersSeen) {
        // Who gets a message without a name may be another one now.
        membersSeen = members;
        leadTargets = {};
        ensureLead(scope);
      }
      if (grew && !userScrolledUp) {
        setTimeout(() => { if (messagesEl) messagesEl.scrollTop = messagesEl.scrollHeight; }, 50);
      }
      old = !r.ok;
    } catch { old = true; }
  }

  function onScroll() {
    if (!messagesEl) return;
    const atBottom = messagesEl.scrollHeight - messagesEl.scrollTop - messagesEl.clientHeight < 40;
    userScrolledUp = !atBottom;
  }
  // What stands above and below the messages comes and goes: who waits for whom, a longer answer, the keys of a phone. Who reads the end goes on reading it.
  function keepsEnd(box) {
    const grows = new ResizeObserver(() => { if (!userScrolledUp) box.scrollTop = box.scrollHeight; });
    grows.observe(box);
    return () => grows.disconnect();
  }

  let sends = $state(false);
  $effect(() => { const was = !sends && goingFrom(place()); if (was) untrack(() => { typed.value ||= was; }); }); // the page went away before anybody had answered
  async function send(body) {
    composeError = '';
    refused = [];
    sends = true;
    mentionOpen = false;
    const here = place(), box = draft(here);
    const back = (why) => { composeError = why; box.value ||= body; }; // what was not sent stands in the box again
    try {
      const got = await fetch(`${API}/teams/${encodeURIComponent(selectedScope)}/messages`, {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ author: 'operator', body: body.trim(), id: idAt(here, body.trim()), by: writer() }),
      });
      const says = await got.json().catch(() => ({}));
      if (says.id || says.error) answeredAt(here);
      if (!got.ok) return back(says.error || r.notSent);
      await refresh();
      if (says.stopped?.length) composeError = r.stopped(says.stopped);
      refused = says.refused ?? [];
    } catch { back(w.agent.noLine); }
    finally { sends = false; }
  }

  // Who gets the message, as the server reads it: every name that is there.
  const named = $derived([...new Set((typed.value.match(/@([a-zA-Z][a-zA-Z0-9_-]*)/g) || []).map(s => s.slice(1)))]);
  const inTeam = $derived((transcript.channel?.members || []).filter((n) => n !== 'operator')); // who is no agent
  const goesTo = $derived([...new Set(named.flatMap((n) => n === 'everyone' ? inTeam
    : n.startsWith('team-') ? sessions.filter((s) => s.team === n.slice(5)).map((s) => s.name)
    : inTeam.includes(n) || sessions.some((s) => s.name === n) ? [n] : []))]);

  // The messages of one agent: what it wrote, and what was written to it.
  const from = $derived(bare ? here.asks.from : '');
  offers(() => (bare && inTeam.length > 1 ? [{ id: 'from', label: w.filter.agent, every: w.filter.everyAgent, ofProject: true, options: inTeam.map((n) => ({ id: n, label: calledOf(n) })) }] : []));
  const filteredMessages = $derived.by(() => {
    const all = (transcript.messages || []).filter((m) => !from || m.author === from || toOf(m).includes(from));
    if (!only) return all;
    // Word-boundary-ish match: #N not followed by another digit
    const re = new RegExp(`#${only}(?!\\d)`);
    return all.filter(m => re.test(m.body || ''));
  });
  const sortedMessages = $derived.by(() => {
    return filteredMessages
      .slice()
      .sort((a, b) => new Date(a.created_at) - new Date(b.created_at));
  });
  const groupedMessages = $derived.by(() => {
    const groups = new Map();
    for (const m of sortedMessages) {
      const day = dayOf(m.created_at);
      if (!groups.has(day)) groups.set(day, []);
      groups.get(day).push(m);
    }
    return [...groups.entries()];
  });

  // As the clock of the person says it, like everywhere else. The day stands in its title.
  function timeHM(ts) {
    if (!ts) return '';
    return new Date(ts).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  }
  // Consecutive same-author messages within 3 min group under one chip.
  const faceOf = (name, by) => (name === 'operator' ? { name: by || r.you } : chatOf(name) || { name }); // by: another person

  function isGrouped(msgs, i) {
    // One name for up to seven messages in a row, so that who looks into a long one still sees whose it is.
    let pos = 0;
    let j = i;
    while (j > 0 && isGroupedShallow(msgs, j)) { pos++; j--; }
    return pos > 0 && pos % 7 !== 0;
  }
  function isGroupedShallow(msgs, i) {
    if (i === 0) return false;
    const prev = msgs[i - 1], cur = msgs[i];
    return prev && prev.author === cur.author && prev.by === cur.by &&
      (new Date(cur.created_at) - new Date(prev.created_at)) < 180000;
  }
  // #12 is a link where the daemon says in which repository the team works. That address is written into the page as HTML below, so what is
  // no address of the web is none, and #12 stays text.
  function repoForMsg(m) {
    const url = (m?.team_github_url || '').replace(/\/+$/, '');
    return /^https?:\/\/[^\s"'<>`\\]+$/.test(url) ? url : '';
  }

  function renderBody(m) {
    let html = m.body || '';
    // escape minimal HTML
    html = html.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
    // @mention
    html = html.replace(/@([a-zA-Z][a-zA-Z0-9_-]*)/g, (_mm, nm) =>
      `<b class="mention">@${nm}</b>`);
    // #12 leads to the ticket.
    const repo = repoForMsg(m);
    if (repo) html = html.replace(/#(\d+)\b/g, (_match, num) => {
      const url = `${repo}/issues/${num}`;
      return `<a class="ticket" href="${url}" target="_blank" rel="noopener" data-ticket-num="${num}">#${num}</a>`;
    });
    return html;
  }

  // A number opens the ticket here, and shows its card on a board that stands beside. With the middle button, or where nobody knows
  // whose ticket it is, it leads to the Git server.
  function onMessagesClick(e) {
    const num = Number(e.target?.closest?.('a.ticket')?.dataset.ticketNum);
    if (!num) return;
    const by = transcript.messages.find((m) => m.id === e.target.closest('[data-message]')?.dataset.message)?.author;
    const link = selectedScope !== 'default' ? ticketLink({ number: num }, selectedScope) : sessions.some((s) => s.name === by) ? ticketLink({ number: num }, '', by) : null;
    link?.onclick(e);
    window.dispatchEvent(new CustomEvent('chepherd-ticket-focus', { detail: { num } }));
  }

  // Truncate long bodies (>2 lines / ~200 chars) — show [show more] toggle.
  function isLong(body) {
    if (!body) return false;
    return body.length > 200 || (body.match(/\n/g) || []).length >= 2;
  }
  function preview(body) {
    if (!body) return '';
    const firstNL = body.indexOf('\n');
    const cut = firstNL > 0 && firstNL < 200 ? firstNL : 200;
    return body.slice(0, cut) + (body.length > cut ? '…' : '');
  }

  // ── @-autocomplete ────────────────────────────────────────────
  // Whom a message can reach: the agents of this team, then the others.
  const mentionCandidates = $derived([...new Set([
    ...inTeam, ...(inTeam.length > 1 ? ['everyone'] : []), ...sessions.map((s) => s.name),
  ])]);

  const mentionFiltered = $derived.by(() => {
    if (!mentionOpen) return [];
    const q = (mentionQuery || '').toLowerCase();
    if (!q) return mentionCandidates.slice(0, 8);
    return mentionCandidates.filter(c => c.toLowerCase().startsWith(q)).slice(0, 8);
  });

  // Re-evaluate whether the autocomplete should be open based on the
  // caret position + current typed.value contents.
  function updateMentionState() {
    if (!composeEl) { mentionOpen = false; return; }
    const caret = composeEl.selectionStart ?? typed.value.length;
    // Walk back from caret to find the most recent '@'. Stop at whitespace
    // or a non-mention character — autocomplete only fires for fresh tokens.
    let i = caret - 1;
    while (i >= 0) {
      const ch = typed.value[i];
      if (ch === '@') break;
      if (/[\s,;]/.test(ch)) { i = -1; break; }
      // Allow letters/digits/_-
      if (!/[a-zA-Z0-9_-]/.test(ch)) { i = -1; break; }
      i--;
    }
    if (i < 0) { mentionOpen = false; return; }
    // The '@' must be at start-of-string or follow whitespace/punctuation —
    // otherwise it's an email address or similar.
    if (i > 0 && !/[\s(,;]/.test(typed.value[i - 1])) {
      mentionOpen = false; return;
    }
    mentionStart = i;
    mentionQuery = typed.value.slice(i + 1, caret);
    mentionOpen = true;
    mentionIndex = 0;
  }

  function acceptMention(handle) {
    if (mentionStart < 0 || !composeEl) return;
    const caret = composeEl.selectionStart ?? typed.value.length;
    const before = typed.value.slice(0, mentionStart);
    const after = typed.value.slice(caret);
    const insert = '@' + handle + ' ';
    typed.value = before + insert + after;
    mentionOpen = false;
    mentionQuery = '';
    mentionStart = -1;
    // Restore caret to just after the inserted token+space.
    const newCaret = (before + insert).length;
    setTimeout(() => {
      if (composeEl) {
        composeEl.focus();
        composeEl.setSelectionRange(newCaret, newCaret);
      }
    }, 0);
  }

  // Compose keys: Enter sends, Shift+Enter newline (Slack-style). When the
  // mention popup is open, ArrowUp/Down navigate, Enter/Tab accept, Esc
  // closes (intercepts the keys before they hit the textarea).
  function handleKeydown(e) {
    if (mentionOpen && mentionFiltered.length > 0) {
      if (e.key === 'ArrowDown') {
        e.preventDefault();
        mentionIndex = (mentionIndex + 1) % mentionFiltered.length;
        return;
      }
      if (e.key === 'ArrowUp') {
        e.preventDefault();
        mentionIndex = (mentionIndex - 1 + mentionFiltered.length) % mentionFiltered.length;
        return;
      }
      if (e.key === 'Enter' || e.key === 'Tab') {
        e.preventDefault();
        acceptMention(mentionFiltered[mentionIndex]);
        return;
      }
      if (e.key === 'Escape') {
        e.preventDefault();
        mentionOpen = false;
        return;
      }
    }
  }

  function handleInput() {
    // After the textarea has updated typed.value (bind:value already fired),
    // re-evaluate the mention popup.
    updateMentionState();
  }

  function handleClickOrSelect() {
    // Caret moved without typing — close popup if we drifted off the token.
    updateMentionState();
  }

  function handleBlur() {
    // Give the popup-click a chance to fire before closing.
    setTimeout(() => { mentionOpen = false; }, 150);
  }

  // ── Default-route hint ────────────────────────────────────────
  // Lazy-fetch the team's lead handle when the scope changes; show in the
  // compose meta strip. If the backend doesn't have the endpoint yet we
  // just leave the hint empty (graceful degrade).
  async function ensureLead(teamName) {
    if (!teamName) return;
    if (leadTargets[teamName] !== undefined) return;
    leadTargets = { ...leadTargets, [teamName]: '' }; // mark in-flight
    try {
      const r = await fetch(`${API}/teams/${encodeURIComponent(teamName)}/lead`);
      if (r.ok) {
        const j = await r.json();
        const lead = j.lead || j.handle || '';
        leadTargets = { ...leadTargets, [teamName]: lead };
        return;
      }
    } catch {}
    // Fallback: scan channel members for known lead roles. We don't have
    // role metadata in the members list, so this is best-effort by handle
    // pattern — backend ticket will plug the real resolver.
    const members = (transcript.channel?.members || []);
    const candidates = ['scrum-master', 'tech-lead', 'orchestrator', 'architect'];
    let lead = '';
    for (const c of candidates) {
      const hit = members.find(m => m === c || m.endsWith('-' + c));
      if (hit) { lead = hit; break; }
    }
    if (!lead && members.length > 0) lead = members[0];
    leadTargets = { ...leadTargets, [teamName]: lead };
  }

  const defaultTarget = $derived(leadTargets[selectedScope] || '');
  const members = $derived(transcript.channel?.members || []);
  // Its terminal moves: it works on an answer. Talk alone would look as if nobody had heard.
  const atWork = $derived(sessions.filter((s) => s.team === selectedScope && s.live && s.idle_seconds < 6 && s.bytes_5m > 0).map((s) => s.name));

  const kindOf = (m) => (m.kind?.startsWith('alert:') ? m.kind.slice(6) : '');
  const toOf = (m) => (m.recipients?.length > 1 ? m.recipients : m.routed_to_default && m.default_target ? [m.default_target] : []);

  // What became of a message, by the names in its row. A row without any says nothing.
  function became(m) {
    const all = [], names = (of) => of.map((n) => calledOf(n));
    if (m.reached_nobody) all.push({ bad: true, text: r.nobody });
    if (m.undelivered?.length) all.push({ bad: true, text: r.notTo(names(m.undelivered)) });
    if (m.failed?.length) all.push({ bad: true, text: r.failed(names(m.failed)) });
    if (m.delivered?.length) all.push({ bad: false, text: r.delivered(names(m.delivered)) });
    for (const text of notAnswered(m, sessions)) all.push({ bad: true, text });
    return all;
  }

  // The daemon says when something new stands here; every 15 seconds the page asks by itself, for the time when that line is broken.
  let evtSource = null;
  function subscribeStream() {
    if (evtSource) { evtSource.close(); evtSource = null; }
    let tok = '';
    try { tok = localStorage.getItem('chepherd-token') || ''; } catch {}
    const q = tok ? ('?token=' + encodeURIComponent(tok)) : '';
    try {
      evtSource = new EventSource(`${API}/teams/${encodeURIComponent(selectedScope)}/stream${q}`);
      evtSource.addEventListener('tick', () => refresh());
      // onerror: EventSource auto-reconnects; the safety poll bridges any gap.
    } catch { evtSource = null; }
  }

  onMount(() => {
    refresh();
    subscribeStream();
    const every = setInterval(refresh, 15000);

    return () => {
      clearInterval(every);
      if (evtSource) { evtSource.close(); evtSource = null; }
    };
  });

  // When the user changes scope via the dropdown, refresh immediately,
  // re-point the live stream at the new team, and fetch the lead-hint.
  $effect(() => {
    selectedScope;
    untrack(() => {
      refresh();
      subscribeStream();
      ensureLead(selectedScope);
    });
  });
</script>

{#snippet choice()}
  <span class="members" role="img" aria-label={members.length ? r.with(members.map((n) => (n === 'operator' ? r.you : calledOf(n)))) : undefined}>
    {#each members.slice(0, 8) as name (name)}<span title={name === 'operator' ? r.you : calledOf(name)}><Face chat={faceOf(name)} size={30} /></span>{/each}
    {#if members.length > 8}<small>{r.more(members.length - 8)}</small>{/if}
  </span>
  <Pick label={r.team} value={selectedScope} onchange={(name) => { selectedScope = name; choose(name); }} data-testid="team-picker">
    {#each teams.length ? teams : [selectedScope] as t (t)}<option value={t}>{projectName(t)}</option>{/each}
  </Pick>
{/snippet}

<section class="transcript" data-testid="team-transcript" data-team={selectedScope}>
  {#if bare}<h2 class="heard">{w.frame.room}</h2>{:else}<header><h2>{w.frame.room}</h2>{@render choice()}</header>{/if}
  {@render above?.()}

  {#if only}
    <div class="filter" data-testid="transcript-filter-chip"><p>{r.only} <b>#{only}</b></p><Button onclick={onall}>{r.showAll}</Button></div>
  {/if}

  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="messages" bind:this={messagesEl} {@attach keepsEnd} onscroll={onScroll} onclick={onMessagesClick}>
    {#each groupedMessages as [day, msgs] (day)}
      <p class="day"><span>{day}</span></p>
      {#each msgs as m, mi (m.id)}
        {#if ['alert:shift', 'theirs'].includes(m.kind)}
          <p class="shift" data-testid="shift-line">{timesHere(m.body)}</p>
        {:else}
          {@const same = isGrouped(msgs, mi)}
          <article class="msg" class:same data-testid="transcript-row" data-kind={m.kind || 'message'} data-message={m.id}>
            {#if !same}<span class="face"><Face chat={faceOf(m.author, m.by)} size={36} /></span>{/if}
            <p class="who"><b class="chip from" class:heard={same}>{m.author === 'operator' ? m.by || r.you : calledOf(m.author)}</b>{#if m.author !== 'operator' && calledOf(m.author) !== m.author}{' '}<span class="handle">@{m.author}</span>{/if} <time datetime={m.created_at} title={new Date(m.created_at).toLocaleString()}>{timeHM(m.created_at)}</time>{#if toOf(m).length} <span>{r.to(toOf(m).map((n) => calledOf(n)))}</span>{/if}</p>
            <div class="says">
              {#if r.kind[kindOf(m)]}<span class="kind {kindOf(m)}">{r.kind[kindOf(m)]}</span>{/if}
              <span class="body">{@html renderBody(isLong(m.body) && !expanded[m.id] ? { ...m, body: preview(m.body) } : m)}</span>
              {#if isLong(m.body)}<button class="expand" type="button" aria-expanded={!!expanded[m.id]} onclick={() => (expanded = { ...expanded, [m.id]: !expanded[m.id] })}>{expanded[m.id] ? r.less : r.whole}</button>{/if}
              {#each became(m) as b (b.text)}<span class="became" class:bad={b.bad} data-testid="became">{b.text}</span>{/each}
            </div>
          </article>
        {/if}
      {/each}
    {/each}
    {#if transcript.scope === selectedScope && !sortedMessages.length}<Empty title={only && transcript.messages.length ? r.noneNames(only) : r.empty} />{/if}
    {#if atWork.length && transcript.messages?.length}<p class="at-work" data-testid="at-work">{r.works(atWork.map((n) => calledOf(n)))}</p>{/if}
    {#if old}<p class="bad" role="status">{r.noLine}</p>{/if}
  </div>

  <footer>
    <div class="write">
      {#if mentionOpen && mentionFiltered.length}
        <ul role="listbox" id="{id}-names" aria-label={r.names} data-testid="mention-popup">
          {#each mentionFiltered as cand, i (cand)}
            <!-- svelte-ignore a11y_click_events_have_key_events -->
            <li role="option" id="{id}-{i}" aria-selected={i === mentionIndex} data-testid="mention-item" onmousedown={(e) => { e.preventDefault(); acceptMention(cand); }} onmouseenter={() => (mentionIndex = i)}>@{cand}</li>
          {/each}
        </ul>
      {/if}
      <SayBox bind:value={typed.value} bind:element={composeEl} label={comments ? w.people.inProject.commentAt : r.label} placeholder={comments ? w.people.inProject.comment : r.write(calledOf(defaultTarget))} onsend={send} testid="transcript" data-testid="transcript-compose"
        onkeydown={handleKeydown} oninput={handleInput} onclick={handleClickOrSelect} onkeyup={handleClickOrSelect} onblur={handleBlur}
        aria-autocomplete="list" aria-controls={mentionOpen ? `${id}-names` : undefined} aria-activedescendant={mentionOpen && mentionFiltered.length ? `${id}-${mentionIndex}` : undefined} />
    </div>
    <p class="to">
      {#if comments}<span data-testid="goes-to">{w.people.inProject.commentWhy}</span>
      {:else if goesTo.length}<span data-testid="goes-to">{r.goesTo(goesTo)}</span>
      {:else if named.length && named[0] !== 'everyone'}<span data-testid="goes-to">{r.noSuch(named[0])}</span>
      {:else if defaultTarget && inTeam.length}<span data-testid="default-target-hint">{r.goesTo([defaultTarget])}</span>
      {:else if !inTeam.length}{r.noAgent}{/if}
    </p>
    {#if composeError}<p class="bad" role="alert">{composeError}</p>{/if}
    {#each refused as one (one.agent)}{#if one.take_over}<TakeOver agent={one.agent} says={one.says} />{:else}<p class="bad" role="alert">{one.says}</p>{/if}{/each}
  </footer>
</section>

<style>
  .transcript { display: flex; flex-direction: column; height: 100%; min-height: 0; container-type: inline-size; }
  header { flex: 0 0 auto; display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); padding: var(--s2) var(--s4); border-bottom: 1px solid var(--line); }
  header h2 { margin-inline-end: auto; }
  .members { display: flex; align-items: center; padding-inline-start: 8px; }
  .members > span { display: inline-flex; margin-inline-start: -8px; border-radius: 50%; box-shadow: 0 0 0 2px var(--ground); }
  small { margin-inline-start: var(--s2); color: var(--soft); }
  @container (max-width: 560px) { .members { display: none; } }
  .filter { flex: 0 0 auto; display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s4); padding: var(--s2) var(--side, var(--s4)); background: var(--tint); }

  .messages { flex: 1; min-height: 0; overflow-y: auto; padding: 0 var(--side, var(--s4)) var(--s4); }
  .day { margin: var(--s4) 0 var(--s2); border-bottom: 1px solid var(--line); padding-bottom: var(--s1); font-size: var(--small); font-weight: var(--w-strong); color: var(--soft); }
  .shift { max-width: 44rem; margin: var(--s3) 0; padding-inline-start: calc(36px + var(--s3)); color: var(--soft); font-size: var(--small); }

  /* One who writes: the face, the name and the time, and below it what they say. */
  .msg { position: relative; max-width: 48rem; margin-top: var(--s4); padding-inline-start: calc(36px + var(--s3)); }
  .same { margin-top: var(--s2); }
  .face { position: absolute; inset-inline-start: 0; top: 2px; }
  .who { font-size: var(--small); color: var(--soft); overflow-wrap: anywhere; }
  .from { font-size: var(--text); color: var(--ink); margin-inline-end: 4px; }
  .who span { margin-inline-start: 4px; }
  .same .who { position: absolute; inset-inline-start: 0; top: 3px; width: 36px; font-size: var(--tiny); visibility: hidden; }
  .same .who span { display: none; }
  .same:hover .who { visibility: visible; }
  .says { overflow-wrap: anywhere; }
  .body { white-space: pre-wrap; }
  .body :global(.ticket) { color: inherit; font-weight: var(--w-strong); text-underline-offset: 3px; }
  .expand { display: block; min-height: 32px; padding: 0; border: 0; background: none; font-size: var(--small); font-weight: var(--w-strong); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  .kind { display: inline-block; margin-inline-end: var(--s2); padding: 0 var(--s2); border: 1px solid var(--edge); font-size: var(--small); font-weight: var(--w-strong); }
  .kind.accomplishment { border-color: var(--sea); color: var(--sea); }
  .became { display: block; color: var(--soft); font-size: var(--small); }
  .bad { color: var(--red); font-weight: var(--w-strong); font-size: var(--small); }
  .at-work { margin-top: var(--s4); padding-inline-start: calc(36px + var(--s3)); color: var(--soft); font-size: var(--small); }
  .messages > :global(.empty) { margin-top: var(--s5); }

  footer { flex: 0 0 auto; padding: var(--s2) var(--side, var(--s4)) var(--s3); }
  .write { position: relative; max-width: 48rem; }
  .to { min-height: 1.5em; margin: var(--s1) var(--s4) 0; color: var(--soft); font-size: var(--small); overflow-wrap: anywhere; }
  footer .bad { margin: 0 var(--s4); }
  ul { position: absolute; inset-inline-start: var(--s3); bottom: calc(100% + 6px); z-index: 5; min-width: 13rem; max-height: 16rem; overflow-y: auto; list-style: none; border: var(--size-stroke) solid var(--ink); background: var(--ground); }
  li { display: flex; align-items: center; min-height: var(--size-tap); padding: 0 var(--s4); cursor: pointer; }
  li[aria-selected='true'] { background: var(--ink); color: var(--ground); }
  @media (pointer: coarse) { .expand { min-height: var(--size-tap); } }
</style>
