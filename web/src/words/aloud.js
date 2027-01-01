// The conversation aloud: what the message box says of it, its two buttons, and what a person has to know.
export default {
  yourLead: 'Your lead',
  speaks: (who) => `${who} speaks`,
  begins: (who) => `${who} is about to speak`,
  letGo: 'Let go to send',
  writes: 'Writing it down',
  thinks: (who) => `${who} is thinking`,
  micOff: 'Your microphone is off',
  hold: 'Hold to talk',
  listens: 'Listening',

  elsewhere: 'You speak on another device now, so this one is quiet.',
  rests: 'Nobody has spoken for a minute, so your microphone is off.',
  silent: (microphone) => `Nothing comes from “${microphone}” so far. If you are speaking, choose another microphone under your picture, Voice, or look whether it is muted.`,
  silentHere: (microphone) => `Nothing comes from ${microphone ? `“${microphone}”` : 'the microphone'} so far. If you are speaking, choose another microphone, or look whether it is muted.`,
  toVoice: 'Open the settings of the voice',
  notWritten: (who, why) => `What you said to ${who} was not written down. ${why}`,
  nothing: 'Nothing was heard.',
  turnedOff: 'You turned the microphone off while you spoke.',

  // Its buttons
  with: (who) => `Speaking with ${who}`,
  aLead: 'your lead',
  holdOrStop: 'Hold to talk, tap to stop',
  turnOn: 'Turn your microphone on',
  turnOff: 'Turn your microphone off',
  begin: (who) => `Speak with ${who}`,
  stop: (who) => `Stop speaking with ${who}`,
  live: 'Talk with Agenity live',
  endLive: 'End the live conversation',
  end: 'End',
};
