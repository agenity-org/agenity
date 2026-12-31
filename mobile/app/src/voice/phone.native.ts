// The ear and the voice of the phone itself. Nothing has to be installed for them.
import { setAudioModeAsync } from 'expo-audio';
import * as Speech from 'expo-speech';
import { File, Paths } from 'expo-file-system';
import { ExpoSpeechRecognitionModule as ear } from 'expo-speech-recognition';
import { Platform } from 'react-native';
import { net } from '../net';
import { lackOf } from './lack';
import type { Ear, Voice } from './talk';

// Bells, bubbles, and the robots of the nineties.
const TOYS = 'com.apple.speech.synthesis.voice.';

const BEGINS = 6000; // so long it may take until it listens: a headset needs its time
const WRITTEN = 1500; // and until a recording is written
let count = 0;

export const phoneEar: Ear = {
  /** With the echo taken out, the phone hears the person while it speaks itself. */
  whileSpeaking: Platform.OS === 'ios',
  /** Android gives the microphone to one at a time, and many of its recognizers take no sound from the app. */
  records: Platform.OS === 'ios',
  /** The recognizers of Android belong to other apps, and hear nothing for one that nobody sees. */
  unseen: Platform.OS === 'ios',
  async allowed() {
    const may = (await ear.getPermissionsAsync()).granted || (await ear.requestPermissionsAsync()).granted;
    // Otherwise the library stops each sound when the app goes away. The ear sets the rest of the session anew when it begins.
    if (may && Platform.OS === 'ios') await setAudioModeAsync({ playsInSilentMode: true, allowsRecording: true, shouldPlayInBackground: true, interruptionMode: 'doNotMix' }).catch(() => {});
    return may;
  },
  async languages() { try { const { locales } = await ear.getSupportedLocales({}); return [...new Set(locales)].sort(); } catch { return []; } },
  listen({ language, records, onBegin, onWords, onLevel, onEnd, onLack }) {
    const file = records ? new File(Paths.cache, `agenity-hears-${Date.now()}-${++count}.wav`) : null;
    // The end of the one before can still be told to this one. It comes before the start of this one, so until then nothing is of this one.
    let over = false, begun = false, since = Date.now(), written = () => {};
    const whole = new Promise<void>((done) => { written = done; });
    const ends = [
      ear.addListener('start', () => { if (!over && !begun) { begun = true; onBegin(); } }),
      ear.addListener('result', (e) => { const words = e.results[0]?.transcript?.trim(); if (!over && begun && words) onWords(words, e.isFinal); }),
      ear.addListener('volumechange', (e) => { if (!over && begun) onLevel(Math.min(1, Math.max(0, (e.value + 2) / 12))); }),
      ear.addListener('error', (e) => { if (over || e.error === 'aborted') return; begun = true; const what = lackOf(e.error, e.message, net.online()); if (what) { stop(); onLack(what); } }),
      ear.addListener('end', () => { if (!over && begun) { end(); onEnd(); } }),
    ];
    const late = setTimeout(() => { if (!over && !begun) { stop(); onLack(net.online() ? 'moment' : 'offline'); } }, BEGINS);
    // They hear on until the recording is written: that is after this has ended.
    const files = file ? [
      ear.addListener('audiostart', (e) => { if (e.uri?.endsWith(file.name)) since = e.timestamp; }),
      ear.addListener('audioend', (e) => { if (e.uri?.endsWith(file.name)) written(); }),
    ] : [];
    function end() { if (over) return; over = true; clearTimeout(late); for (const one of ends) one.remove(); try { ear.abort(); } catch { /* it has ended */ } }
    let kept: ReturnType<typeof finish> | undefined;
    async function finish() {
      end();
      if (!file) return null;
      await Promise.race([whole, new Promise((done) => { setTimeout(done, WRITTEN); })]);
      for (const one of files) one.remove();
      try { return file.exists ? { bytes: await file.bytes(), since } : null; } catch { return null; } finally { try { if (file.exists) file.delete(); } catch { /* the phone empties this folder itself */ } }
    }
    const stop = () => { kept ??= finish(); };
    try {
      ear.start({
        ...(language ? { lang: language } : {}), interimResults: true, continuous: true, addsPunctuation: true, iosVoiceProcessingEnabled: true,
        iosCategory: { category: 'playAndRecord', categoryOptions: ['defaultToSpeaker', 'allowBluetooth'], mode: 'voiceChat' },
        volumeChangeEventOptions: { enabled: true, intervalMillis: 100 },
        ...(file ? { recordingOptions: { persist: true, outputDirectory: Paths.cache.uri, outputFileName: file.name, outputSampleRate: 16000, outputEncoding: 'pcmFormatInt16' as const } } : {}),
      });
    } catch { stop(); setTimeout(() => onLack('microphone'), 0); } // whoever listens has to have it first
    return { stop, finish: () => (kept ??= finish()) };
  },
};

export const phoneVoice: Voice = {
  async voices() {
    let all: Speech.Voice[] = [];
    try { all = await Speech.getAvailableVoicesAsync(); } catch { /* it has none */ }
    const one = (v: Speech.Voice, name = v.name) => ({ id: v.identifier, name, language: v.language, good: v.quality === 'Enhanced' });
    if (Platform.OS === 'ios') return all.filter((v) => !v.identifier.startsWith(TOYS)).map((v) => one(v));
    // Android calls them en-us-x-tpf-local, and the same one once more with -network.
    const has = new Set(all.map((v) => v.identifier)), count: Record<string, number> = {};
    const twice = (id: string) => id.endsWith('-language') || id.endsWith('-network') && has.has(id.replace(/network$/, 'local'));
    return all.filter((v) => !twice(v.identifier))
      .sort((a, b) => a.identifier.localeCompare(b.identifier)).map((v) => one(v, `Voice ${count[v.language] = (count[v.language] ?? 0) + 1}`));
  },
  say(text, { language, voice, rate, deeper }) {
    let stop = () => {};
    const done = new Promise<void>((resolve) => {
      let over = false;
      const end = () => { if (!over) { over = true; clearTimeout(late); resolve(); } };
      const late = setTimeout(end, 4000 + text.length * 170); // a phone that never says that it has ended
      stop = () => { end(); Speech.stop(); };
      Speech.speak(text, { ...(language ? { language } : {}), ...(voice ? { voice } : {}), rate, pitch: deeper ? 0.85 : 1, useApplicationAudioSession: true, onDone: end, onStopped: end, onError: end });
    });
    return { done, stop: () => stop() };
  },
};
