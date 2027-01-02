// A person signs in at a service that they connect (docs/adr/0090). What the service asks to be allowed stands beside this in its own words.
const list = (all) => all.join(' and ');

export default {
  goes: (host) => `Sign in at ${host}`,
  /** Before the click: where that is, what is asked for, and what comes of it. */
  asks: 'It is asked for:',
  asksNothing: 'You see there what you allow.',
  besides: (hosts) => `${list(hosts)} ${hosts.length === 1 ? 'takes' : 'take'} part in it.`,
  uses: {
    tools: 'Agents use it in your name then, in each project where it is used, whoever gives them work.',
    all: 'It is used in your name then, for everybody here.',
    other: 'It is used in your name then.',
  },
  /** At the one account that is used for everybody now. */
  inUse: { tools: (mine) => (mine ? 'agents use it in your name' : 'agents use it'), all: (mine) => (mine ? 'used in your name for everybody' : 'used for everybody') },
  onlyWho: 'Only who may change this Agenity can connect an account here, one for everybody.',
  wants: (scopes) => `It wants to be allowed more: ${list(scopes)}.`,
  looks: (name) => `Asking ${name} where you sign in …`,
  lookAgain: 'Ask again',
  /** A service that takes only a client that somebody has registered there. */
  typed: (host) => `${host} wants to know Agenity first. Register it there with this address, and type what you get.`,
  back: 'Address to come back to',
  client: 'Client ID',
  secret: 'Secret, if you get one',
  missing: 'The client ID is missing.',
  aKey: 'I have a key',
  at: (host) => `signed in at ${host}`,
  asked: 'a sign-in, if it wants one',
  later: 'A sign-in, if it wants one. With Try it Agenity itself asks the place where people sign in what it needs, before you say yes and without an account. You see where that is before you go there.',
  /** How it was when the browser is back, by the word in the address. */
  came: {
    yes: (name) => `You are signed in, and ${name} is connected.`,
    no: 'You did not say yes there. Nothing is connected.',
    again: 'This sign-in took too long, or did not begin in this browser. Begin it once more.',
    changed: 'What came back does not belong to where you signed in. Nothing is connected.',
    failed: 'The service did not take the sign-in. Nothing is connected.',
    silent: 'The service does not answer now. Nothing is connected. Try it again in a moment.',
    unstored: 'You have signed in, but the account could not be kept. Nothing is connected.',
  },
};
