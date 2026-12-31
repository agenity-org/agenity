<!--
  HomeView reads the first page from the daemon and shows it: a project, all of them, or the only one there
  is. What is new shows by itself, and it goes with the page through the past (lib/moment.svelte.js).

  Props:
    project            its name, or null for all of them. Without it the one that was chosen here last
    onproject(name)    the person wants another one
    onwork(name)       they want to see what an agent does
    pane               it stands beside others, and not beside the conversation
    hero, fell, state, corner, sheetOf  see Home. The hero stands there only when the project has tickets, else the sentence
-->
<script>
  import { itself, page } from '../../lib/chats.svelte.js';
  import { courseOf, follow } from '../../lib/courses.svelte.js';
  import { onDestroy, untrack } from 'svelte';
  import { homeAt, onHome, watchHome } from '../../lib/home.svelte.js';
  import { cameAt, known as knownOf } from '../../lib/kept.svelte.js';
  import { seen } from '../../lib/moment.svelte.js';
  import Home from './Home.svelte';

  let { project = undefined, onproject = () => {}, onwork = () => {}, hero = null, fell = null, state: charts = null, corner = null, pane = false, sheetOf = undefined } = $props();

  const KEY = 'ws-home';
  let last = $state((() => { try { return localStorage.getItem(KEY); } catch { return null; } })()); // null: all of them
  const chosen = $derived(project === undefined ? last : project);
  function show(name) {
    last = name;
    onproject(name);
    try { if (name === null) localStorage.removeItem(KEY); else localStorage.setItem(KEY, name); } catch {}
  }

  // What the daemon said last, and of which moment. Whatever is of another one than the page shows goes away: from now to the
  // past and back at once, and while somebody drags as soon as the next answer takes longer than a blink.
  let is = $state.raw({ home: null, at: 0 }), trouble = $state(''), late = $state(false);
  const other = $derived(!!is.home && is.at !== seen());
  const waits = $derived(other && (late || !!trouble || !is.at !== !seen()));
  $effect(() => {
    is;
    late = false;
    if (!other) return;
    const soon = setTimeout(() => { late = true; }, 300);
    return () => clearTimeout(soon);
  });
  let watch = null;
  $effect(() => {
    is = { home: knownOf(homeAt(chosen))?.value ?? null, at: 0 }; // what it said when the person was here last
    watch = watchHome(chosen, (got, why, gone, at) => {
      if (gone) { show(null); return; }
      if (got) is = { home: got, at };
      trouble = why;
    }, untrack(seen));
    return () => watch.end();
  });
  $effect(() => watch?.goTo(seen()));
  // In a moment that is over nothing can be answered here.
  $effect(() => { const home = is.home; if (!pane) onHome.shows(home ? (home.past || waits ? [] : [...home.questions, ...home.look].map((q) => q.id)) : trouble ? [] : null); });
  onDestroy(() => { if (!pane) onHome.shows([]); });

  const one = $derived(hero && is.home && !is.home.all ? is.home.name : ''), known = $derived(courseOf(one));
  $effect(() => follow(one));
</script>

<Home home={is.home} of={homeAt(chosen)} since={is.at ? 0 : cameAt(homeAt(chosen))} {waits} {trouble} hero={!known || known.course?.many ? hero : null} {fell} state={charts} {corner} {sheetOf} {onwork} onproject={show} onchat={(name) => page.showsChat(name || itself()?.name || '')} onsent={() => watch?.again()} />
