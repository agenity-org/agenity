<!-- Icon: every sign of the page, in one hand: lines of one width in the colour of the text beside them. The word beside it, or the label of the button, says what it means. -->
<script>
  let { name, size = 18 } = $props();
  const LINES = {
    chat: 'M5 5h14a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-6.5L8 21v-4H5a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2z',
    project: 'M3 7.5A2.5 2.5 0 0 1 5.5 5h3.2l2.3 2.5h7.5A2.5 2.5 0 0 1 21 10v6.5a2.5 2.5 0 0 1-2.5 2.5h-13A2.5 2.5 0 0 1 3 16.5z',
    room: 'M9.5 4 7.5 20M16.5 4l-2 16M4 9.2h16.5M3.5 14.8H20',
    board: 'M5 4.5h2.5a1 1 0 0 1 1 1v13a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1v-13a1 1 0 0 1 1-1zM10.8 4.5h2.5a1 1 0 0 1 1 1v7a1 1 0 0 1-1 1h-2.5a1 1 0 0 1-1-1v-7a1 1 0 0 1 1-1zM16.6 4.5H19a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1h-2.4a1 1 0 0 1-1-1v-10a1 1 0 0 1 1-1z',
    agents: 'M9 11.5a3.2 3.2 0 1 0 0-6.4 3.2 3.2 0 0 0 0 6.4zM3 19.5c.5-3.3 2.9-5 6-5s5.5 1.7 6 5M16 11.3a2.6 2.6 0 1 0-.8-5M17.5 14.7c2 .5 3.2 2 3.5 4.3',
    terminal: 'M5 4.5h14a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-11a2 2 0 0 1 2-2zM7 9.5l3 2.5-3 2.5M12.5 15H17',
    changes: 'M12 4v9M7.5 8.5h9M7.5 19h9',
    view: 'M5 4.5h14a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-11a2 2 0 0 1 2-2zM13 4.5v15',
    side: 'M5 4.5h14a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-11a2 2 0 0 1 2-2zM9 4.5v15',
    plus: 'M12 5v14M5 12h14',
    settings: 'M4 7.5h8.5M17 7.5h3M4 16.5h3M11.5 16.5H20M14.8 9.7a2.2 2.2 0 1 0 0-4.4 2.2 2.2 0 0 0 0 4.4zM9.2 18.7a2.2 2.2 0 1 0 0-4.4 2.2 2.2 0 0 0 0 4.4z',
    more: 'M5.5 12h.01M12 12h.01M18.5 12h.01',
    sun: 'M12 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6 7 7M17 17l1.4 1.4M5.6 18.4 7 17M17 7l1.4-1.4',
    moon: 'M20 14.2A8 8 0 1 1 9.8 4a6.5 6.5 0 0 0 10.2 10.2z',
    out: 'M10 4.5H6a1.5 1.5 0 0 0-1.5 1.5v12A1.5 1.5 0 0 0 6 19.5h4M14.5 8l4 4-4 4M18 12H9.5',
    down: 'M7 10l5 5 5-5',
    close: 'M6.5 6.5l11 11M17.5 6.5l-11 11',
    star: 'M12 4l2.4 5 5.6.7-4.1 3.8 1.1 5.5-5-2.8L7 19l1.1-5.5L4 9.7 9.6 9z',
    wave: 'M4 10.5v3M8 7.5v9M12 4.5v15M16 7.5v9M20 10.5v3',
    reload: 'M19.5 12a7.5 7.5 0 1 1-2.2-5.3M19.5 4v4h-4',
    back: 'M14.5 6l-6 6 6 6',
    next: 'M9.5 6l6 6-6 6',
    person: 'M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM4.5 20.5c.8-3.9 3.7-6 7.5-6s6.7 2.1 7.5 6',
    costs: 'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM12 7.5V12l3 2',
    skill: 'M4 6.5c2.6-1.3 5.4-1.3 8 .5 2.6-1.8 5.4-1.8 8-.5V18.5c-2.6-1.3-5.4-1.3-8 .5-2.6-1.8-5.4-1.8-8-.5zM12 7v12',
    text: 'M6.5 3.5h7.5L18.5 8v11a1.5 1.5 0 0 1-1.5 1.5H6.5A1.5 1.5 0 0 1 5 19V5a1.5 1.5 0 0 1 1.5-1.5zM8.5 11.5h6.5M8.5 15.5h6.5',
    role: 'M5 4.5h14a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-11a2 2 0 0 1 2-2zM8.7 12a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM5.8 16.2c.4-1.5 1.5-2.2 2.9-2.2s2.5.7 2.9 2.2M14.5 9.5H18M14.5 13.5H18',
    phone: 'M8.5 3h7A1.5 1.5 0 0 1 17 4.5v15a1.5 1.5 0 0 1-1.5 1.5h-7A1.5 1.5 0 0 1 7 19.5v-15A1.5 1.5 0 0 1 8.5 3zM11 17.8h2',
    check: 'M5 12.5l4.5 4.5L19 7.5',
    info: 'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM12 11v5M12 7.9h.01',
  };
</script>

<svg class="icon" viewBox="0 0 24 24" width={size} height={size} fill="none" stroke="currentColor" stroke-width={name === 'more' ? 2.8 : name === 'wave' ? 2.4 : 1.8} stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={LINES[name] || LINES.view} /></svg>

<style>
  .icon { flex: 0 0 auto; display: block; }
</style>
