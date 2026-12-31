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
  awaited: 'A new command counts for it. It works on as it is until somebody types that.',
  other: (there, here) => `What Agenity has installed there is of version ${there}, and this Agenity is ${here}. A new command brings it up to date. What you have set there stays.`,
  refused: (why) => `The last call was not let in: ${why}`,
  run: (name) => `Connect ${name}`,
  take: 'First take this file. The command looks for it in the folder in which you type it.',
  file: (name) => `Download ${name}`,
  how: 'Type this into a terminal that reaches the cluster:',
  once: (until) => `It stands here only now, and counts once, until ${when(until)}. Whoever has it can take the place of this cluster and gets the code of your projects, so give it to nobody else.`,
  needs: 'What it needs',
  you: 'You: Helm 3.14 or newer, and the right to install a rule for the whole cluster. That rule holds what Agenity starts there to one form, without root and without a key.',
  cluster: (to, from = []) => `The cluster: Kubernetes 1.30 or newer, a network that holds a NetworkPolicy, and a way out to ${to}${from.length ? ` and to ${from.join(' and ')}, where the images are` : ''}.`,
  hurdles: 'When something stands in the way',
  hurdlesSay: 'A proxy, a registry of your own, a right that you do not have',
  hurdle: (images = [], look = '') => [
    { what: 'You may not create a namespace', does: 'Write the name of one that you have after --namespace, and leave --create-namespace out.' },
    { what: 'You may not install a rule for the whole cluster', does: 'Take a namespace with nothing else in it: without that rule, what Agenity installs there could start any Pod in it. Then add:', code: '--set elsewhere.kubernetes.admissionPolicy=false' },
    { what: 'The cluster gets out only over a proxy', does: 'Add its address:', code: '--set-string home.proxy=http://proxy.example.org:3128' },
    { what: 'Your company signs certificates itself', does: 'Add the file with the certificate that it signs with:', code: '--set-file home.ca=ca.pem' },
    { what: 'Images come only from a registry of your own', does: `Copy ${images.join(' and ')} there, and add their new names:`, code: '--set image.repository=registry.example.org/agenity --set elsewhere.kubernetes.image.repository=registry.example.org/agenity-agent' },
    { what: 'That registry asks for a sign-in', does: 'Add the name of the Secret in that namespace that has it:', code: "--set 'image.pullSecrets[0].name=registry'" },
    { what: 'The command has worked, and nothing comes', does: 'What Agenity has installed there says why:', code: look },
  ],
  stays: 'What you add stays there. You do not have to add it again to a later command.',
  over: 'That command counts no more. Get a new one.',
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
