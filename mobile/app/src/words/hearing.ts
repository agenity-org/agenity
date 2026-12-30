// What the conversation aloud says when the phone does not listen, and what helps.
import type { Lack } from '../voice/lack';

export default {
  title: (what: Lack, language: string) => ({
    forbidden: 'Agenity may not listen',
    dictation: 'Dictation is switched off',
    language: `This phone does not understand ${language}`,
    offline: 'This phone has no network',
    microphone: 'The microphone does not answer',
    moment: 'This phone cannot turn speech into text right now',
  })[what],
  why: (what: Lack, ios: boolean) => ({
    forbidden: ios ? 'Its page in the settings has two switches for that: Microphone and Speech Recognition. Switch both on and come back.' : 'Allow it the microphone in the settings and come back.',
    dictation: ios ? 'Without it an iPhone turns no speech into text. Open Settings, then General, then Keyboard, and switch on “Enable Dictation”. When you come back, we go on.' : 'Switch it on in the settings of the phone. When you come back, we go on.',
    language: 'Choose another one, or write instead.',
    offline: 'It needs one to understand you. We go on as soon as it is back.',
    microphone: 'Perhaps a call or another app is using it. I keep trying.',
    moment: 'I keep trying. You can write meanwhile.',
  })[what],
  settings: 'Open the settings',
  language: 'Choose a language',
  again: 'Try now',
  write: 'Write instead',
};
