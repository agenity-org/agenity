// The pages for visitors: /, /docs, /download, /brand and /vs. They say what Agenity does today, in the words of the app, and nothing that is only planned.
// What a sentence here promises stands in the README with how it was tried. The names of steps, columns and places come from the files of the app.
const day = 'on 31 December 2026'; // when somebody last read what is said here of other products

export default {
  title: 'Agenity: say what you want, and your agents build it',
  description: 'One page and a phone app for all your AI agents. They work on your own computer or in your own cluster, on your subscriptions. Open source.',
  nav: { docs: 'The first hour', get: 'Get it', github: 'GitHub' },
  footer: { open: 'Agenity is open source, under the MIT licence.', beside: 'Beside other tools', brand: 'The look', openova: 'OpenOva packages it for its platform' },

  home: {
    title: 'Say what you want. Your agents build it, and somebody else sees that it works.',
    about: 'You speak with one lead. It writes the tickets, starts more agents when the work needs them, and asks you only what nobody but you can answer. All of it runs on your own computer or in your own cluster, on your subscriptions.',
    get: 'Get Agenity',
    docs: 'Read the first hour',
    board: 'The Board of an example project, with a column for each step from Wishes to Proven. One ticket waits for you. The conversation with Agenity stands beside it.',
    madeUp: 'All pictures here are the page itself, with a project that we made up.',

    goes: 'How it goes',
    say: { title: 'You say it', text: 'You write or you speak. Your lead asks what it needs to know and begins. When there is no project yet, Agenity makes one on your Git server.', picture: 'New work on a phone: a field for what you want to get done, and below it the leads that are there already.' },
    answer: { title: 'You answer what only you can', text: 'Your questions stand in the Inbox, with the answers to tap. Until you answer, the lead says what goes on without it.', picture: 'The Inbox on a phone: one question that waits for you, with its answers to tap.' },
    proven: { title: 'It is done when it was seen to work', text: 'A ticket counts only when an agent that did not build it has used it, or you have. It says what was seen, and you can say that it does not work.', picture: 'A ticket on a phone: when it is proven, how far it is, and two buttons, It works and It does not work.' },

    runs: 'What it runs on',
    has: [
      ['Your subscriptions', 'Claude, ChatGPT, and the plans for GLM and Kimi. When one is nearly used up, its agents hand their work over to the next one, where its maker allows that.'],
      ['Models that cost per use', 'Models of other makers, and those at an address of your own. Where Agenity knows the price of a model, an agent stops at the sum that you set.'],
      ['Your Git server', 'GitHub, GitLab, Gitea or Bitbucket. The code stays there, and the tickets too, except at Bitbucket.'],
      ['Your computer or your cluster', 'Linux, macOS 13 or newer, or Kubernetes 1.30 or newer. In a cluster each agent has a container of its own, and on a computer with podman or Docker too.'],
      ['Your phone', 'The app has the same five places as the page. It is new: for Android it is in each release, for the iPhone you build it yourself.'],
    ],

    young: 'Agenity is young',
    youngWhy: 'It is good for demos and for use inside your own company. Much of it was tried with the real programs and a stand-in for the servers behind them. The README says for each part what was tried, and with what.',
    status: 'Read what was tried',

    start: 'Start it',
    startWhy: 'It says at which address its page is, and where your sign-in token lies.',
  },

  docs: {
    title: 'The first hour',
    about: 'From nothing to a lead that works for you: first on your computer or in your cluster, then the same in the page.',

    computer: 'On your computer',
    computerWhy: 'Linux, or macOS 13 or newer.',
    install: { title: 'Install it and start it', text: 'It is one program. It goes into .local/bin in your home, and nobody has to be an administrator for that. It runs until you press Ctrl+C.' },
    open: { title: 'Open the page', text: 'Agenity prints the address of its page and the file in which your sign-in token stands. Open the address, and paste the token.' },
    missing: { title: 'See whether something is missing', text: 'Your agents are programs of their makers: Claude Code for Claude, Codex for ChatGPT, OpenCode for other models. Without containers they have to be on your computer. This command looks for git, for Claude Code and for the image of your agents, and says how to get what is not there.' },
    boxes: { title: 'Give each agent a container of its own', text: 'Without podman or Docker your agents work directly on your computer, with your files and your rights, and are not kept apart from each other. For anything that you do not trust, build their image in a clone of the repository first, and start Agenity again.' },

    cluster: 'In your cluster',
    clusterWhy: 'Kubernetes 1.30 or newer, with helm and kubectl on your computer.',
    chart: { title: 'Install the chart', text: 'The last line of the first command gives each agent a Pod of its own: without root, without rights in the cluster, and with a limit for its memory.' },
    forward: { title: 'Open the page', text: 'As long as this runs, the page is at http://localhost:8080/app/.' },
    token: { title: 'Read your sign-in token', text: 'Then paste it into the page.' },
    clusterToday: 'Claude Code and OpenCode run in a cluster today, Codex does not.',

    page: 'Then, in the page',
    pageWhy: 'Four steps, and each one shows what is connected already. You can change all of it later.',
    wants: 'Then say what you want to get done',
    wantsWhy: 'Your lead asks what it needs to know, makes the tickets and begins. You can close the page: the work goes on, and Home says what waits for you when you come back.',

    where: 'Where you find what',
    places: [
      ['home', 'What waits for you, and how your projects stand.'],
      ['state', 'How far a project is, when it is likely done, and what stands still.'],
      ['board', 'Which ticket is where.'],
      ['team', 'Who works, on which model, with the terminal of each agent.'],
      ['library', 'What was decided and why. Ask in your own words, and you get the places that say it.'],
    ],

    wrong: 'When something does not work',
    wrongWhy: 'An agent that cannot start says why in Team. What you find nowhere, write as an issue: with what you did, what you saw, and what “agenity version” says.',
    issue: 'Write an issue',
    on: 'Read on',
    readme: 'README: every setting, and what was tried',
    decisions: 'Why it is built the way it is',
    architecture: 'What is where in the program',
  },

  get: {
    title: 'Get Agenity',
    about: 'Free and open source, under the MIT licence. You need no account with us.',
    mac: { title: 'macOS', text: 'macOS 13 or newer, for Apple silicon and for Intel.' },
    linux: { title: 'Linux', text: 'For amd64 and arm64.' },
    windows: { title: 'Windows', text: 'There is no build for Windows.' },
    releases: 'All releases',
    phone: 'On your phone',
    phoneWhy: 'Write and speak with your agents, answer their questions, and see how far your projects are. In Agenity open My devices, behind your picture, and scan the code with the app.',
    android: { title: 'Android', text: 'Android 8 or newer. The file Agenity-android.apk is in each release. The app is in no store.' },
    iphone: { title: 'iPhone', text: 'You build it yourself on a Mac. The app is in no store.', how: 'How to build it' },
    cluster: { title: 'In a cluster', text: 'The chart lies in the repository.', how: 'Install the chart' },
  },

  brand: {
    title: 'The look of Agenity',
    about: 'For whoever writes about Agenity or builds something beside it. The page, the phone app and these pages take all of it from one file.',

    mark: 'The mark',
    markWhy: 'Five lines, as of a voice: you speak with Agenity, and it answers. In the app it is the button in the middle.',
    file: 'The mark as a file',
    name: 'The name is Agenity, with one capital letter. The command is written small.',

    colours: 'The colours',
    coloursWhy: 'A colour is named after its job and not after its hue, so the look can change and every rule stays. The number is the contrast: 4.5 is enough for text, and 3 for a border.',
    colourSets: (first, others) => `Whoever uses Agenity chooses the colours under their picture, Appearance. Here are those of ${first}, with which it begins. The others are ${others}.`,
    looks: { light: 'Light', dark: 'Dark' },
    jobs: {
      ground: 'What everything lies on', ink: 'What one reads first, and full buttons', soft: 'What one reads second', sun: 'Agenity itself, and the place where one is',
      red: 'Only what needs this person', sea: 'Work that is going on', good: 'What is done and right', warn: 'What is worth a look', tint: 'A part that stands back a little', edge: 'The border of what one can use', line: 'Between two things, for decoration only',
    },
    contrast: { ground: 'ink on it', tint: 'ink on it', sun: 'letters on it', other: 'on the ground' },

    letters: 'The letters',
    lettersWhy: 'Archivo, in three weights: 800 for what stands above, 600 for what counts, 400 for all else.',
    sample: 'What waits for you',
    licence: 'Archivo is by The Archivo Project Authors, under the SIL Open Font License 1.1. We pass its files on unchanged, together with that licence.',
    source: 'Archivo at its makers',
    readLicence: 'Read the licence',

    doIt: 'Please do',
    dos: ['Keep red for what the reader has to do.', 'Say in words what goes well. No colour stands for it.', 'Show the page as it is, light or dark, with a project that is made up.'],
    dont: 'Please do not',
    donts: ['Draw the mark in other colours than the ink, the ground and the sun.', 'Stretch it, tilt it, or give it a shadow.', 'Use it so that it looks as if we had made or approved something of yours.'],
  },

  vs: {
    title: 'Agenity beside other tools',
    about: 'Agenity does not replace these three. It runs the first one, takes models from the second, and leaves the third its work. What stands here about them was read at their own pages.',
    read: `Read there ${day}`,
    theirs: 'What it is',
    together: 'Together with Agenity',
    alone: 'When you need nothing around it',
    claude: {
      name: 'Claude Code',
      is: [
        'The coding agent of Anthropic, in your terminal.',
        'It can give a side task to a subagent, which works in a context window of its own and returns a summary.',
        'It can also run a team: several sessions with a lead, which share a list of tasks and write to each other, and you can speak with each of them. That is experimental, and one switches it on.',
      ],
      sources: [['Subagents', 'https://code.claude.com/docs/en/sub-agents'], ['Agent teams', 'https://code.claude.com/docs/en/agent-teams']],
      with: [
        'An agent on your Claude subscription is Claude Code itself. You can open its terminal and type there.',
        'It works in one team with agents on Codex and OpenCode, so with models of other makers too.',
        'Its work stands in the tickets of your Git server, and a ticket counts only when somebody who did not build it has used it.',
        'When its subscription is nearly used up, another agent goes on in the same conversation.',
      ],
      enough: 'One piece of work that you follow yourself, in one terminal.',
    },
    openrouter: {
      name: 'OpenRouter',
      is: ['A service that gives you hundreds of models at one address, and goes over to another one by itself when one does not answer.'],
      sources: [['Quickstart', 'https://openrouter.ai/docs/quickstart']],
      with: [
        'You connect it under Connectors, as an address of your own, and choose the model that an agent runs on.',
        'What that costs you read at OpenRouter: Agenity does not know its prices. Write a price into a file, as the README shows, and an agent stops at the sum that you set.',
      ],
      enough: 'A program of your own that calls a model.',
    },
    tmux: {
      name: 'tmux',
      is: ['A program that holds several terminals in one, and lets them run on in the background while you are away.'],
      sources: [['The wiki of tmux', 'https://github.com/tmux/tmux/wiki']],
      with: [
        'Agenity shows the terminals of your agents in its page, also side by side, and you type into them there.',
        'It adds what is not a terminal: the tickets, what the agents write to each other, and the questions for you.',
        'It shows agents only. Your editor, your builds and your shell stay where they are.',
      ],
      enough: 'Terminals without agents, or one agent that you look after yourself.',
    },
  },
};
