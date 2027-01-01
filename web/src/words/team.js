// Team: who works, on what and whether it goes on; what comes by itself; and what each one did, called and made (docs/adr/0069).
const times = (n) => (n > 1 ? `${n} times` : '');
const files = (n) => (n > 1 ? `${n} files` : '');
const lines = (s) => [s.added ? `+${s.added}` : '', s.removed ? `-${s.removed}` : ''].filter(Boolean).join(' ');
const no = (n) => (n ? `#${n}` : '');
const join = (...parts) => parts.filter(Boolean).join(' · ');

const step = {
  hidden: 'Words that are for one person alone',
  failed: 'It did not work',
  person: 'a person',
  // Each says a step in one line, and what one reads second: (step) => [title, more]
  told: (s) => [s.title || 'It was told something', s.by ? `From ${s.by}` : s.of === 'person' ? 'From a person' : ''],
  thought: (s) => (s.of === 'plan' ? [s.title || 'Its plan', s.more ? `${s.more} of its plan done` : ''] : [s.title || s.more, s.title ? s.more : '']),
  read: (s) => ({
    file: ['Read ' + (s.count > 1 ? files(s.count) : s.title), s.count > 1 ? `${s.title} and others` : ''],
    search: ['Searched the files', s.title],
    web: ['Looked on the web', s.title],
    ticket: [`Read ticket ${no(s.ticket)}`, s.title],
    known: ['Looked up what the project knows', s.title],
  })[s.of] ?? [s.title || 'Looked at something', s.more],
  called: (s) => [s.title || s.more || 'Ran something', join(s.title ? s.more : '', times(s.count))],
  made: (s) => ({
    file: [`Changed ${s.title}`, join(lines(s), times(s.count))],
    ticket: [`Made ticket ${no(s.ticket)}`, s.title],
    merge: [s.ticket ? `Merged ${no(s.ticket)}` : 'Merged', s.title],
    lesson: ['Wrote down what it learned', s.title],
    agent: [`Started ${s.by || s.title || 'an agent'}`, s.by ? s.title : ''],
  })[s.of] ?? [`Made ${s.title || 'something'}`, s.more],
  said: (s) => [s.title || 'Its answer', s.more],
  gave: (s) => [s.of === 'helper' ? 'Gave a part of it to a helper' : `Wrote to ${s.by || 'another agent'}`, s.title],
  asked: (s) => [s.title || 'Asked a question', 'A question to a person'],
  stopped: (s) => [s.title ? 'It got no answer' : 'It was interrupted', s.title],
};

export default {
  title: 'Team',
  why: 'Who works for you, on what, and whether it goes on.',
  whys: {
    now: 'Everybody who works at this moment, whatever program they are.',
    scheduled: 'What comes by the clock, does one thing and is gone.',
    events: 'What comes when something happens, does one thing and is gone.',
    kagent: 'Agents that belong to others and do something for you.',
    finished: 'What each agent did, called and made. Tap one to read it.',
  },
  tabs: { now: 'At work', agents: 'Agents', scheduled: 'Scheduled', events: 'Event-driven', kagent: 'kagent', finished: 'Finished' },
  shown: 'How they are shown',
  hows: { steps: 'Steps', terminals: 'Terminals', list: 'List' },
  running: (n, all) => (n < all ? `${n} of ${all} agents run` : n === 1 ? 'One agent runs' : `All ${n} run`),
  works: (n) => (n === 1 ? '1 works at this moment' : `${n} work at this moment`),
  nobodyRuns: 'Nobody works now',
  nobodyRunsWhy: (n) => (n === 1 ? '1 agent is stopped. Start it under Agents.' : `${n} agents are stopped. Start them under Agents.`),
  toAgents: 'To the agents',
  heads: ['Agent', 'What it does, or when it comes', 'Runs on', 'State'],
  ordered: (by) => `Ordered by ${by || 'you'}`, orderedOn: (by, whose) => `Ordered by ${by || 'you'}, on ${whose ? `the subscription of ${whose}` : 'your subscription'}`,
  new: 'New agent',

  // One step
  step,
  steps: 'What it does',
  toSteps: 'Back to the tiles of everybody at work',
  noStep: 'Nothing yet',
  noStepsWhy: 'What it does stands here as soon as it does something.',
  thought: 'Thought',
  waitsForYou: 'It waits for your word',

  // One agent, while it works and after its end
  one: {
    the: 'what it did',
    not: 'What it did cannot be read now',
    gone: 'There is no such agent',
    goneWhy: 'It was deleted together with its project, or you may not see it.',
    shows: 'What of it',
    did: 'Steps', made: (n) => `Made ${n}`, called: (n) => `Called ${n}`, raw: 'Raw',
    terminal: 'Terminal', change: 'Change', interrupt: 'Interrupt', message: 'Message',
    interrupted: 'It was told to stop what it does. It waits for your word now.',
    changeOf: (name) => `Change the program or model of ${name}`,
    by: 'Ordered by', program: 'Program', on: 'Subscription', where: 'Runs in', worked: 'Works for', took: 'Took', tokens: 'Tokens', tickets: 'Tickets', ended: 'Ended', from: 'Took over from', before: 'The one before', next: 'Handed over to', after: 'The one after', of: 'Comes from',
    you: 'You', yours: 'Yours', ofAnother: (name) => `That of ${name}`, noPlan: 'None',
    told: 'What it was told', alone: 'By itself', earlier: (n) => (n === 1 ? '1 step before' : `${n} steps before`), parts: (n) => (n === 1 ? 'Show 1 part before' : `Show ${n} parts before`),
    left: (n) => `${n} steps in the middle are not here any more. The raw record has them.`,
    silent: 'Its program tells nothing about its steps. What it writes stands in its terminal.',
    times: (n) => (n === 1 ? 'once' : `${n} times`), failed: (n) => (n === 1 ? '1 failed' : `${n} failed`),
    madeNone: 'It has made nothing so far', madeNoneEnd: 'It has made nothing', calledNone: 'It has called nothing so far', calledNoneEnd: 'It has called nothing',
    rawWhy: 'What its program itself wrote down, line by line.', rawEnd: 'Its last lines. The whole of it is in the file.', load: 'Load the file', rawNone: 'Its program wrote no record, or the record was deleted.', rawThe: 'its raw record',
    things: { file: 'File', ticket: 'Ticket', merge: 'Merged', lesson: 'Learned', agent: 'Agent', command: 'Command', agenity: 'Agenity', tool: 'Tool' },
    thing: (m) => (m.of === 'ticket' || m.of === 'merge' ? join(no(m.ticket), m.title) : m.title),
    changed: (m) => join(lines(m), m.count > 1 ? `${m.count} times` : ''),
  },
  // How one ended
  how: { removed: 'Deleted', ended: 'Ended', failed: 'It did not work', handed_over: 'Handed over', done: 'Done', stopped: 'Stopped', moved: 'Went to another project' },
  kinds: { agent: 'Agent', scheduled: 'Scheduled', event: 'Event-driven', call: 'By a call' },

  // Those that are gone
  past: {
    the: 'the finished agents',
    not: 'The finished agents cannot be read now',
    find: 'Find in what they did',
    person: 'Whose', everybody: 'Of everybody', me: 'Mine',
    kind: 'What kind', all: 'All kinds', agents: 'Agents', auto: 'What came by itself',
    since: 'Since', sinces: { day: 'Today', week: '7 days', month: '30 days', all: 'All that is kept' },
    none: 'Nobody has finished yet',
    noneWhy: 'When an agent is deleted or hands over, what it did stays here.',
    noneFound: 'Nobody fits what you look for',
    more: 'Show earlier ones',
    steps: (n, said) => (n === 1 ? '1 step' : `${said} steps`), tokens: (n) => `${n} tokens`,
    list: 'Finished agents',
  },

  // What comes by itself
  auto: {
    the: 'what comes by itself',
    not: 'What comes by itself cannot be read now',
    elsewhere: (starts, place) => `${starts}, time of ${place}`,
    list: { scheduled: 'By the clock', events: 'When something happens', kagent: 'Agents of others' },
    none: { scheduled: 'Nothing comes by the clock', events: 'Nothing comes with an event', kagent: 'No agent of others works for you' },
    noneWhy: {
      scheduled: 'An agent can come every morning, do one thing, and be gone.',
      events: 'An agent can come when a ticket is merged or a check is red, do one thing, and be gone.',
      kagent: 'An agent that runs in kagent, or another one with a card, can do a task for you by the clock or with an event.',
    },
    ofProject: 'What it is for', at: 'When', does: 'What it does', on: 'Runs on', owner: 'Whose', next: 'Next', today: 'Today', lets: 'What may come of it',
    onlyLog: 'It stands in its record only',
    usual: 'The subscription with the most room',
    offline: 'Off', proposed: (by) => `${by} proposes it. Switch it on, and it begins.`, isOff: (why) => (why ? `It is off: ${why}` : 'It is off'),
    used: (tokens, all) => `${tokens} of ${all} tokens`, usedMoney: (usd, all) => `${usd} of ${all} dollars`,
    states: { waits: 'Waits', runs: 'Works', said: 'Works', done: 'Done', failed: 'It did not work', stopped: 'Stopped', dropped: 'Left out' },
    never: 'Never ran',
    runs: 'What it did last', noRuns: 'It has not run yet.',
    run: 'Run now', stop: 'Stop', on_: 'Switch on', off: 'Switch off', edit: 'Change', delete: 'Delete',
    runNow: 'It begins now',
    deletes: (name) => ({ title: `Delete ${name}?`, text: 'It does not come any more. What its runs did stays under Finished.', yes: 'Delete' }),
    notYours: (name) => `Only ${name} can change it.`,
    address: 'Its address for calls', cardAddress: 'Its address for other agents', secret: 'Make a new secret', secretIs: 'The new secret. It is shown only now', copy: 'Copy', copied: 'Copied',
  },

  // A new one, or one that is changed
  make: {
    title: 'New agent', edit: (name) => `Change ${name}`,
    kinds: {
      agent: ['Agent', 'Stays in the team and works on tickets'],
      scheduled: ['Scheduled', 'Comes by the clock, does one thing, is gone'],
      events: ['Event-driven', 'Comes when something happens'],
      kagent: ['kagent', 'An agent of others does it'],
    },
    noProject: 'It needs a project', noProjectWhy: 'Begin a project first. What comes by itself works for one.',
    name: 'Name', nameLike: 'Morning look', project: 'Project',
    starts: 'What starts it', clock: 'The clock', event: 'Something happens', call: 'A call from outside', callWhy: 'It gets an address and a secret of its own. Whoever has both can start it.',
    time: 'At', days: 'On which days', dayNames: { mon: 'Mon', tue: 'Tue', wed: 'Wed', thu: 'Thu', fri: 'Fri', sat: 'Sat', sun: 'Sun' },
    often: 'How often', once: 'Once a day', hourly: 'Every hour', every: (n) => `Every ${n} hours`, zone: (zone) => `Times of ${zone}`,
    happens: 'When this happens',
    does: 'What it does', doesLike: 'Look which tickets wait for longer than two days, and tell the lead.',
    on: 'Runs on', onWhy: 'On your own subscription. A run works alone, reads and never changes the code.',
    may: 'What may come of it', mays: { ticket: 'A ticket', page: 'A page to look at', lead: 'A word to the lead', question: 'A question to you' }, mayWhy: 'Without one of these its answer stands in its record only.',
    limits: 'Limits', minutes: 'Minutes for one run', tokens: 'Tokens for one run', dayTokens: 'Tokens for one day',
    card: 'Address of its card', cardWhy: 'kagent shows it with the agent. It ends in agent-card.json, or is the address of the agent.', key: 'Its key', keyWhy: 'Only where it asks for one. It is kept like a password and never shown again.', keyStays: 'One is kept. Leave it empty to keep that one.',
    cancel: 'Cancel', create: 'Create', save: 'Save', back: 'Back',
    needs: { Name: 'Give it a name.', Does: 'Say what it does.', card: 'It needs the address of the card.' },
  },
};
