// What is missing when the phone does not turn speech into text. The recognizers of the two kinds of phones say it in their own
// way, and the library between them and us gives one name to several things: "service-not-allowed" is dictation that is off,
// and also a recognizer that is not available for a moment; "network" is, on an iPhone, a process of the phone itself. Each
// of these needs another answer (docs/adr/0038).
export type Lack = 'forbidden' | 'dictation' | 'language' | 'offline' | 'microphone' | 'moment';

/** These pass by themselves, and the app tries again. The others need the person. */
export const passes = (what: Lack) => what === 'offline' || what === 'microphone' || what === 'moment';

/** Sentences of the library (expo-speech-recognition) that tell apart what its names do not. A test looks for them there. */
export const THEIRS = {
  dictation: 'Assets are not installed, Siri or Dictation is disabled.', // the errors 102 and 201 of Apple
  rights: 'Insufficient permissions',
  microphone: ['The audio input is busy', 'Audio route changed and failed to restart the audio engine', 'Audio recording error.'],
};
/** Nobody spoke, or the app has ended it itself. The recognizer says that it has ended, and begins anew. */
const NOTHING = ['aborted', 'no-speech', 'speech-timeout', 'client'];

/** online is what the phone itself says about its network. null: nothing is missing. */
export function lackOf(error: string, message: string, online: boolean): Lack | null {
  if (NOTHING.includes(error)) return null;
  if (error === 'not-allowed' || message === THEIRS.rights) return 'forbidden';
  if (error === 'language-not-supported') return 'language';
  if (error === 'service-not-allowed' && message === THEIRS.dictation) return 'dictation';
  if (error === 'interrupted' || THEIRS.microphone.includes(message)) return 'microphone';
  return online ? 'moment' : 'offline';
}
