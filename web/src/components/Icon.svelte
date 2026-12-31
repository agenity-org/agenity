<!-- Icon: every sign of the page, in one hand: lines of one width in the colour of the text beside them. The word beside it, or the label of the button, says what it means. -->
<script>
  let { name, size = 18 } = $props();
  const LINES = {
    chat: 'M5 5h14a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-6.5L8 21v-4H5a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2z',
    project: 'M3 7.5A2.5 2.5 0 0 1 5.5 5h3.2l2.3 2.5h7.5A2.5 2.5 0 0 1 21 10v6.5a2.5 2.5 0 0 1-2.5 2.5h-13A2.5 2.5 0 0 1 3 16.5z',
    room: 'M9.5 4 7.5 20M16.5 4l-2 16M4 9.2h16.5M3.5 14.8H20',
    home: 'M3 11l9-8 9 8v10h-6v-6H9v6H3z',
    state: 'M3 3v18h18M7 9l4 4 3-3 6 7',
    board: 'M4 4h4v16H4zM10 4h4v10h-4zM16 4h4v13h-4z',
    library: 'M4 4h5v16H4zM9 4h5v16H9zM15 5l4-1 3 15-4 1z',
    agents: 'M8 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM1.5 21c0-4 3-6.5 6.5-6.5s6.5 2.5 6.5 6.5M16 3.5a4 4 0 0 1 0 7M18.5 14.5c2.5 1 4 3.2 4 6.5',
    terminal: 'M5 4.5h14a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-11a2 2 0 0 1 2-2zM7 9.5l3 2.5-3 2.5M12.5 15H17',
    changes: 'M12 4v9M7.5 8.5h9M7.5 19h9',
    view: 'M5 4.5h14a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-11a2 2 0 0 1 2-2zM13 4.5v15',
    side: 'M5 4.5h14a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-11a2 2 0 0 1 2-2zM9 4.5v15',
    plus: 'M12 5v14M5 12h14',
    settings: 'M4 7.5h8.5M17 7.5h3M4 16.5h3M11.5 16.5H20M14.8 9.7a2.2 2.2 0 1 0 0-4.4 2.2 2.2 0 0 0 0 4.4zM9.2 18.7a2.2 2.2 0 1 0 0-4.4 2.2 2.2 0 0 0 0 4.4z',
    more: 'M5.5 12h.01M12 12h.01M18.5 12h.01',
    menu: 'M4 7h16M4 12h16M4 17h16',
    send: 'M12 20V4M5 11l7-7 7 7',
    halt: 'M7 7h10v10H7z',
    sun: 'M12 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6 7 7M17 17l1.4 1.4M5.6 18.4 7 17M17 7l1.4-1.4',
    moon: 'M20 14.2A8 8 0 1 1 9.8 4a6.5 6.5 0 0 0 10.2 10.2z',
    out: 'M10 4.5H6a1.5 1.5 0 0 0-1.5 1.5v12A1.5 1.5 0 0 0 6 19.5h4M14.5 8l4 4-4 4M18 12H9.5',
    down: 'M6 9l6 6 6-6',
    load: 'M12 4v11M7 10.5l5 5 5-5M5 20h14',
    close: 'M5 5l14 14M19 5L5 19',
    star: 'M12 4l2.4 5 5.6.7-4.1 3.8 1.1 5.5-5-2.8L7 19l1.1-5.5L4 9.7 9.6 9z',
    mic: 'M12 3a3 3 0 0 1 3 3v5a3 3 0 0 1-6 0V6a3 3 0 0 1 3-3zM5.5 11.5a6.5 6.5 0 0 0 13 0M12 18v3',
    muted: 'M15 10V6a3 3 0 0 0-5.7-1.3M9 9v2a3 3 0 0 0 4.6 2.5M5.5 11.5a6.5 6.5 0 0 0 10.6 5M18.5 11.5a6.5 6.5 0 0 1-.6 2.7M12 18v3M4 4l16 16',
    wave: 'M3 10v4M7.5 6v12M12 3v18M16.5 7v10M21 10v4',
    reload: 'M19.5 12a7.5 7.5 0 1 1-2.2-5.3M19.5 4v4h-4',
    back: 'M14.5 6l-6 6 6 6',
    next: 'M9.5 6l6 6-6 6',
    person: 'M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM4.5 20.5c.8-3.9 3.7-6 7.5-6s6.7 2.1 7.5 6',
    costs: 'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM12 7.5V12l3 2',
    skill: 'M4 6.5c2.6-1.3 5.4-1.3 8 .5 2.6-1.8 5.4-1.8 8-.5V18.5c-2.6-1.3-5.4-1.3-8 .5-2.6-1.8-5.4-1.8-8-.5zM12 7v12',
    text: 'M6.5 3.5h7.5L18.5 8v11a1.5 1.5 0 0 1-1.5 1.5H6.5A1.5 1.5 0 0 1 5 19V5a1.5 1.5 0 0 1 1.5-1.5zM8.5 11.5h6.5M8.5 15.5h6.5',
    role: 'M5 4.5h14a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-11a2 2 0 0 1 2-2zM8.7 12a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM5.8 16.2c.4-1.5 1.5-2.2 2.9-2.2s2.5.7 2.9 2.2M14.5 9.5H18M14.5 13.5H18',
    phone: 'M8.5 3h7A1.5 1.5 0 0 1 17 4.5v15a1.5 1.5 0 0 1-1.5 1.5h-7A1.5 1.5 0 0 1 7 19.5v-15A1.5 1.5 0 0 1 8.5 3zM11 17.8h2',
    cluster: 'M9 3.5h6v5H9zM3.5 15.5h6v5h-6zM14.5 15.5h6v5h-6zM12 8.5V12M6.5 15.5V12h11v3.5',
    check: 'M5 12.5l4.5 4.5L19 7.5',
    info: 'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM12 11v5M12 7.9h.01',
  };
</script>

<svg class="icon" viewBox="0 0 24 24" width={size} height={size} fill="none" stroke="currentColor" stroke-width={name === 'more' ? 3 : name === 'wave' ? 2.4 : 2} stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={LINES[name] || LINES.view} /></svg>

<style>
  .icon { flex: 0 0 auto; display: block; }
</style>
