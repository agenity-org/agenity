// Plays what the voice of Agenity has made. It leaves the audio session as the ear has set it: with
// the echo taken out, and through the loudspeaker.
import { type AudioPlayer, createAudioPlayer } from 'expo-audio';
import { File, Paths } from 'expo-file-system';
import type { Play } from './service';

const BEGINS = 3000, LATE = 3000; // so long a sound may take to begin, and to say that it has ended

// One player for good, and with keepAudioSessionActive: else iOS ends the session after each sound, and with it the ear.
let player: AudioPlayer | null = null, count = 0;

export const play: Play = ({ bytes, kind, seconds }, rate) => {
  let stop = () => {};
  const heard = new Promise<boolean>((resolve) => {
    const file = new File(Paths.cache, `agenity-says-${Date.now()}-${++count}.${kind}`), timers: ReturnType<typeof setTimeout>[] = [];
    let over = false, news: { remove(): void } | undefined;
    const end = (was: boolean) => {
      if (over) return;
      over = true;
      for (const t of timers) clearTimeout(t);
      news?.remove();
      try { player?.pause(); player?.replace(null); } catch { /* it plays nothing */ } // what stays in it goes on when the app comes back
      try { if (file.exists) file.delete(); } catch { /* the phone empties this folder itself */ }
      resolve(was);
    };
    stop = () => end(true);
    try {
      file.create();
      file.write(bytes);
      player ??= createAudioPlayer(null, { keepAudioSessionActive: true, allowsExternalPlayback: false });
      const one = player;
      news = one.addListener('playbackStatusUpdate', (s) => { if (s.error) end(false); else if (s.didJustFinish) end(true); });
      one.replace(file.uri);
      one.setPlaybackRate(rate);
      one.play();
      timers.push(setTimeout(() => { if (!(one.currentTime > 0)) end(false); }, BEGINS));
      timers.push(setTimeout(() => end(true), (seconds / rate) * 1000 + BEGINS + LATE)); // a call has stopped it, or the headphones are out
    } catch { end(false); }
  });
  return { heard, stop: () => stop() };
};
