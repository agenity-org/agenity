// The clusters somewhere else that call this Agenity (docs/adr/0045), in the settings.
const HOUR = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit' });
const DATE = new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });
const when = (at) => {
  const t = new Date(at);
  return t.toDateString() === new Date().toDateString() ? HOUR.format(t) : DATE.format(t);
};

export default {
  title: 'Clusters',
  lede: 'A Kubernetes cluster of your own, in your building or anywhere else, can run the checks of your projects. It calls this Agenity: nobody opens a port there, and no key of it leaves it.',
  what: 'your clusters',
  notShown: 'Your clusters could not be shown',
  none: 'No cluster is connected yet.',
  name: 'The name that you give it',
  example: 'Our building',
  connect: 'Get the command',
  state: {
    here: (since) => `Connected since ${when(since)}`,
    silent: (since) => `Its line has been down since ${when(since)}. It calls again by itself as soon as it can.`,
    expected: (until) => `It has not called yet. Its command counts until ${when(until)}.`,
    late: () => 'It did not call in time. It needs a new command.',
  },
  refused: (why) => `The last call was not let in: ${why}`,
  run: (name) => `Connect ${name}`,
  take: 'First take this file. The command looks for it in the folder in which you type it.',
  file: (name) => `Download ${name}`,
  how: 'Type this into a terminal that reaches the cluster:',
  once: (until) => `It stands here only now, and counts once, until ${when(until)}. Whoever has it can take the place of this cluster and gets the code of your projects, so give it to nobody else.`,
  needs: 'What it needs',
  you: 'You: Helm 3.14 or newer, and the right to install a rule for the whole cluster. That rule holds what Agenity starts there to one form, without root and without a key.',
  cluster: (to, from = []) => `The cluster: Kubernetes 1.30 or newer, a network that holds a NetworkPolicy, and a way out to ${to}${from.length ? ` and to ${from.join(' and ')}, where the images are` : ''}.`,
  copy: 'Copy the command',
  copied: 'Copied',
  notCopied: 'This browser does not let the page copy. Select the command and copy it yourself.',
  close: 'Close',
  connected: (name) => `${name} is connected.`,
  choose: 'Choose where the checks run',
  runsChecks: 'It is chosen for the checks of your projects.',
  checksWait: 'The checks wait from then on, until you choose another place for them.',
  again: 'New command',
  againFor: (name) => `A new command for ${name}`,
  remove: 'Take out',
  removeIt: (name) => `Take ${name} out`,
  sure: (command) => `It is not let in any more from then on. What Agenity has installed there you remove with: ${command}`,
  keep: 'Keep it',
};
