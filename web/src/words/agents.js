// Agents: whoever works for the person, seen as a conversation, as a terminal, and by what each one did, made and wrote down (docs/adr/0078).
const say = (n) => new Intl.NumberFormat('en').format(n);

export default {
  tabs: { chat: 'Chat', terminal: 'Terminal', steps: 'Steps', results: 'Results', record: 'Record' },
  new: 'New agent', newShort: 'New',

  // The list at the right
  list: 'Your agents',
  many: (n) => (n === 1 ? '1 agent' : `${say(n)} agents`),
  fold: 'Fold the list', unfold: 'Open the list',
  choose: (name) => `${name}. Choose somebody else`,
  tiles: 'All as tiles',
  all: 'All of them in full', allWhy: 'With their subscriptions and places',
  nobody: 'Nobody with this state',

  // The filter
  state: 'State', every: 'Every state',
  states: { now: 'At work', stopped: 'Stopped', scheduled: 'On a schedule', events: 'On an event', elsewhere: 'From elsewhere', finished: 'Finished' },

  // The tiles
  atWork: 'Who works now',
  nobodyRuns: 'Nobody works now',
  nobodyRunsWhy: (n) => (n === 1 ? '1 agent is stopped.' : `${say(n)} agents are stopped.`),
  nobodyStopped: 'Nobody is stopped',
  toStopped: 'Show who is stopped',

  // One agent
  files: 'The files it changed',
  tools: 'What it used',
  raw: 'What its program wrote down',

  // The Team room
  waits: 'Who waits for whom',
  look: 'Look', waitsAll: (n) => `All ${n}`,
};
