// What an agent waits for, why it does not answer, and what a person can do with it. Also why this page cannot go on.
const NO_LINE = 'No connection to Agenity. Try again.';

export default {
  noLine: NO_LINE,
  didNot: (status) => `This did not work (${status}). Try again.`,

  /** A moment, as the clock of the person shows it. */
  at: (time) => `at ${time}`,
  onAt: (day, time) => `on ${day} at ${time}`,

  // Why it does not answer
  halt: {
    limit: (until) => `Limit reached, free again ${until}`,
    day: (until) => `Daily limit used up, free again ${until}`,
    money: 'Its money is used up',
    model: 'Its model is not there',
    plan: 'Its subscription is refused',
    signIn: 'Sign-in ended',
  },
  advice: {
    model: (model) => `Its account does not have the model ${model}. Its lead was told. An agent on another model can take its place.`,
    plan: (maker) => `${maker} refuses its subscription: it has ended, or a payment is due. Pay it at the maker, or connect another one under your picture, My subscriptions.`,
    limit: (halt) => `${halt}. The agent goes on by itself then.`,
    signIn: (maker) => `Its ${maker} sign-in has ended. The agent goes on after you sign in again.`,
  },
  silent: {
    from: (names, why) => `No answer yet from ${names.join(', ')}: ${why}`,
    limit: (maker, until) => `the limit of the ${maker} plan is reached, free again ${until}.`,
    day: (of, until) => `the daily limit of ${of} is used up, free again ${until}.`,
    money: 'its money is used up.',
    model: 'its account does not have the model that it was started on.',
    plan: (maker) => `${maker} refuses its subscription: it has ended, or a payment is due.`,
    signIn: (maker) => `the ${maker} sign-in has ended. Sign in again to get it.`,
  },

  // What it waits for, when it should run and does not. `why` is a sentence of the daemon.
  back: {
    signIn: (maker) => `The ${maker} sign-in has ended. Sign in again, then it starts by itself.`,
    queued: 'It starts when it is its turn.',
    starting: 'It is starting.',
    atTime: (time) => `at ${time}`,
    itsTurn: 'when it is its turn',
    waiting: (when, why) => `It is started again ${when}. Now it does not run${why ? `: ${why}` : '.'}`,
    stopped: (why) => (why ? `It is stopped: ${why}` : 'It is stopped. Start it to go on.'),
    off: (why) => `It does not run. Agents do not come back by themselves here${why ? `: ${why}` : '.'}`,
    not: (why) => `It did not come back${why ? `: ${why}` : '.'}`,
  },

  // What a person can do with it
  does: { restart: 'Restart', start: 'Start', fresh: 'Start fresh', stop: 'Stop', delete: 'Delete' },
  files: {
    stay: 'Its files stay.',
    goAlong: 'Its files stay, also those in no commit. Only what programs make again, as node_modules, is not there any more.', // in a container of its own
  },
  asks: {
    fresh: (name, files) => ({ title: `Start ${name} fresh?`, text: `${name} forgets this conversation and begins a new one. ${files}`, yes: 'Start fresh' }),
    delete: (name, stays, ends) => ({
      title: `Delete ${name}?`,
      text: `${name} goes out of the list and its conversation ends for good. ${stays}${ends ? '' : ' To go on later, use Stop instead.'}`,
      yes: 'Delete',
    }),
    restart: (name, files) => ({ title: `Restart ${name}?`, text: `${name} cannot go on with its conversation, it begins a new one. ${files}`, yes: 'Restart' }),
    stop: (name, files) => ({ title: `Stop ${name}?`, text: `${name} cannot go on with its conversation. When you start it again, it begins a new one. ${files}`, yes: 'Stop' }),
    // When a person has read the reason against it
    anyway: {
      start: (name) => ({ title: `Start ${name} anyway?`, yes: 'Start it anyway' }),
      fresh: (name) => ({ title: `Start ${name} anyway?`, yes: 'Start it anyway' }),
      restart: (name) => ({ title: `Restart ${name} anyway?`, yes: 'Restart it anyway' }),
      stop: (name) => ({ title: `Stop ${name} anyway?`, yes: 'Stop it anyway' }),
      delete: (name) => ({ title: `Delete ${name} anyway?`, yes: 'Delete it anyway' }),
    },
  },
  // What stays of an agent that somebody deletes
  kept: {
    there: 'Its commits stay at the Git server. Its container goes away with all else, and you read first when that is something that lies nowhere else.',
    folder: (folder) => `The files it made stay in ${folder}, where Agenity runs. To have them on your computer, use “Download all” under Changes first.`,
    files: 'The files it worked on stay.',
  },
  notDone: {
    start: (name) => `${name} has not started.`,
    fresh: (name) => `${name} has not started.`,
    restart: (name) => `${name} was not restarted.`,
    stop: (name) => `${name} was not stopped.`,
    delete: (name) => `${name} was not deleted.`,
  },
  doing: {
    start: (name) => `Starting ${name} …`,
    restart: (name) => `Restarting ${name} …`,
    fresh: (name) => `Starting ${name} fresh …`,
    stop: (name) => `Stopping ${name} …`,
    delete: (name) => `Deleting ${name} …`,
  },
  done: {
    start: (name) => `${name} is started.`,
    restart: (name) => `${name} is restarted.`,
    fresh: (name) => `${name} begins anew.`,
    stop: (name) => `${name} is stopped.`,
    delete: (name) => `${name} is deleted.`,
  },

  // A new one
  name: {
    none: 'Give it a name.',
    space: (better) => `A name cannot have a space in it. Try "${better}".`,
    slash: 'A name cannot have / or \\ in it.',
    taken: (name) => `The name "${name}" is taken. Choose another one.`,
  },
  noSubscription: 'Connect a subscription first, under your picture, My subscriptions.',
  noAccountAt: (host) => `The repository of this project is at ${host}. Connect your account there first, under Connectors.`,

  // Its work goes on with another model. `model` is the one that it goes on with.
  continue: {
    title: (name) => `Continue ${name} with …`,
    why: 'Its name, its role, its files and your chat stay.',
    nothing: 'Nothing is connected that it could go on with.',
    asRole: 'As its role says',
    noChoice: 'Without your choice',
    perUse: 'costs per use',
    on: (subscription) => `on ${subscription}`,
    from: (source, program) => `${source}, with ${program}`,
    subscription: (name, program) => `On your subscription ${name}, with ${program}`,
    ranOn: 'it ran on this',
    runsOn: 'it runs on this now',
    untried: '“Not tried yet” means: we have not measured this model at such work. You can use it.',
    noLonger: (name, model) => `${name} stays on ${model}, and your choice no longer counts.`,
    stays: (name, model) => `${name} stays on ${model} and goes on with its work.`,
    starts: (name, model) => `${name} starts on ${model}, and goes on from its tickets and its commits.`,
    noNote: (name, model) => `${name} cannot write a note now. So it goes on as ${model} from its tickets and its commits.`,
    leads: (name, model) => `${name} writes down where everything stands. ${model} reads that, and then leads in its place, with the same name, plan and helpers.`,
    helps: (name, model) => `${name} finishes what it is doing, writes down where it is, and goes on as ${model} on the same branch with the same tickets.`,
    elsewhere: 'It gets a new container there. Its files come along, also those in no commit, and only what programs make again, as node_modules, does not.',
    // The same model in another place
    places: 'The same model, somewhere else',
    ranHere: 'it ran here',
    runsHere: 'it runs here now',
    staysThere: (name) => `${name} stays where it is and goes on with its work.`,
    goesThere: (name, stopped, stays) => `${stopped ? `${name} starts there` : `${name} finishes what it is doing and goes on there`}, with the same model, tickets and chat. ${stays ? stays + ' ' : ''}If it does not start there, it goes on where it is.`,
    saidThere: (name) => `${name} stays where it is.`,
    saidMoves: (name) => `${name} moves soon.`,
    yesThere: 'Stay there',
    yesMove: 'Move it there',
    anyway: 'Do it anyway',
    comesBack: { note: 'Writes its note, then comes back into this installation', starts: 'Comes back into this installation now', soon: 'Comes back into this installation when it has nothing to do' },
    moves: { note: 'Writes its note, then moves into a container of its own', starts: 'Moves into a container of its own now', soon: 'Gets a container of its own when it has nothing to do' },
    ifNot: (name, model) => `If ${model} does not start, ${name} stays as it is.`,
    saidStays: (name, model) => `${name} stays on ${model}.`,
    saidStarts: (name, model) => `${name} starts on ${model}.`,
    saidSoon: (name, model) => `${name} goes on as ${model} soon.`,
    yesStay: (model) => `Stay on ${model}`,
    yes: (model) => (model ? `Continue with ${model}` : 'Continue'),
    step: {
      note: (model) => `Writes its note, then goes on as ${model}`,
      starts: (model) => `${model} starts`,
      reads: (model) => `${model} reads the note, then takes over`,
      soon: (model) => `Goes on as ${model} soon`,
    },
  },

  // The choice of a model
  choose: {
    perUse: 'Models that cost per use',
    perUseWhy: 'You pay for each answer.',
    looking: 'Looking what there is …',
  },

  // Agenity itself
  itself: {
    off: (why) => `It cannot answer now: ${why}`,
    works: 'It answers at the moment',
    starts: 'It is starting',
    ready: 'Ready',
    untried: 'not tried yet for this',
    above: 'Above all your projects',
    used: (percent) => `${percent}% used`,
    fresh: (when) => `, fresh again ${when}`,
    cost: (usd) => `about $${usd} an answer`,
    usual: 'the usual one',
    title: 'On which model does Agenity answer?',
    why: 'The choice counts from your next message on. The conversation goes on.',
    nothing: 'Nothing is connected that Agenity could answer on.',
    subscription: (name, program) => `On your ${name}, with ${program}`,
    untriedWhy: '“Not tried yet” means: we have not tested how well this model passes on what you say. You can use it.',
    more: 'To have more to choose from, connect another subscription under your picture, or a source of models that cost per use under Connectors.',
    yes: 'Use this model',
    said: (model) => `Agenity answers on ${model} from your next message on.`,
  },

  // The sign-in to a Git server, when the person comes back from there
  git: {
    connected: 'You signed in, and your account is connected.',
    refused: 'You did not agree there, so nothing is connected.',
    again: 'This sign-in was too old, or it did not begin in this browser. Nothing is connected. Try it once more.',
    failed: 'The sign-in did not work, and nothing is connected. Try it once more. If it stays so, connect with a token.',
    app: '', // SetupGit says what the service has answered
    other: 'Somebody else is signed in here than the person who began, so nothing is connected. What they made there is not lost: they sign in here and try again within an hour.',
    silent: 'The Git service did not answer when you came back. What you made there is not lost: try again within an hour.',
  },

  // This page
  page: {
    signInAgain: 'You have to sign in again. Load this page again.',
    noAccess: 'You have no access any more. Load this page again; if that does not help, ask whoever gave you access.',
    keepsNothing: 'This browser keeps no data for this page, so you cannot sign in.',
    silent: 'Agenity does not answer. Try again.',
    keepsAsking: 'Agenity does not answer. This page keeps asking. If you have to sign in first, load it again.',
  },
};
