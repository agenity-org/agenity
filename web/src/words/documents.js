// A person signs in at a place of documents, for what is theirs there (docs/adr/0050, 0097). at is what its connector is called. What the service itself calls
// things, and the steps there, come from the connector.
import sources from './sources.js';

export default {
  folders: 'Choose folders',
  foldersOf: (account) => `Choose folders of ${account}`,
  rests: sources.rests,
  off: 'It is switched off, and nothing from here is found. What was read stays as it is.',
  alone: (at) => `The agents here run as the same user as Agenity itself. So an agent could take this sign-in, and read with it all that you may open at ${at}. As soon as somebody else uses this Agenity too, the connection rests.`,
  signIn: 'Sign in again',
  signInOf: (account) => `Sign in again as ${account}`,

  disconnect: sources.disconnect,
  disconnectIt: sources.disconnectIt,
  disconnects: (n, number, others, at) => `The sign-in is destroyed, and what was read is deleted here${n ? `: ${sources.files(n, number)}` : ''}${others ? ', also in other projects' : ''}. At ${at} nothing changes.`,
  gone: (n, number, at) => `Disconnected. ${n ? `${sources.files(n, number)} and the sign-in are` : 'The sign-in is'} deleted here. ${at} keeps your permission until you remove it there:`,
  goneKept: (n, number, at) => `${sources.files(n, number)} ${n === 1 ? 'is' : 'are'} deleted here, but the sign-in could not be destroyed. Remove the permission at ${at} now:`,
  permissions: (at) => `Your permissions at ${at}`,

  // Signing in.
  signTitle: (at) => `Connect ${at}`,
  how: (at) => `You sign in at ${at}, and it asks whether Agenity may read your files. Agenity then reads the folders that you choose, and nothing else.`,
  which: 'What you want to connect',
  sitesAll: 'You can choose from every site that you may open.',
  sitesSome: 'You can choose from the sites that your administrator has opened for this Agenity.',
  browser: (at) => `Sign in at ${at}`,
  withCode: 'Use a code instead',
  onlyCode: (at) => `${at} cannot send your browser back to this address. So you get a code, and enter it there.`,
  getCode: 'Get a code',
  codeTitle: (at) => `Enter this code at ${at}`,
  code: 'Your code',
  toCode: (at) => `Open the page of ${at}`,
  codeEnds: (when) => `It counts until ${when}. This goes on by itself as soon as you have signed in.`,
  codeOnly: 'Enter a code only when you have asked for it yourself, as you did now.',
  begin: 'Begin again',
  waits: (at) => `Waiting for you to sign in at ${at}`,
  // How a sign-in ended.
  ended: {
    connected: (at) => `You are signed in at ${at}. Now choose its folders in the Library.`,
    late: () => 'The sign-in took too long, or it was begun in another browser. Begin again.',
    other: () => 'You have signed in with another account than before. Sign in with the same one, or connect the other one beside it.',
    refused: (at) => `${at} did not let Agenity in, or you said no. Nothing is connected.`,
    admin: () => 'Your organization lets only an administrator allow this. Ask them to allow the application with the ID below, then sign in again.',
    registration: (at) => `${at} does not take this application, or not the address of this Agenity. Look at what was entered.`,
    busy: (at) => `${at} has too much to do at the moment. Try it again in a few minutes.`,
    silent: (at) => `${at} did not answer. Nothing is connected.`,
    signed_out: (at) => `${at} has ended this sign-in. Begin again.`,
    resting: () => 'Nothing is connected. Several people use this Agenity now, and its agents are not kept apart from it.',
    off: (at) => `${at} is switched off or not there any more. Nothing is connected.`,
  },
  application: 'The ID of the application',

  // As whom Agenity comes there.
  registerTitle: (at) => `Make this Agenity known to ${at}`,
  register: (at) => `${at} lets in only applications that it knows. That is done once, by somebody who may register one in your organization.`,
  notMay: (at) => `This Agenity is not known to ${at} yet. The person who has set it up can enter it here, once.`,
  steps: (at) => `What to do at ${at}`,
  stepsSay: 'A few steps, once',
  registers: (at) => `Open the application registrations of ${at}`,
  reach: 'Which sites',
  reachSome: 'Opened sites',
  reachAll: 'Every site',
  reachWhy: { some: 'An administrator opens each site for this application.', all: 'People choose from every site that they may open themselves. An administrator allows it once.' },
  save: 'Save and go on',
  change: 'Change the application',
  notSaved: 'This was not saved',
};
