// Plays what the voice of Agenity has made. It leaves the audio session as the ear has set it: with
// the echo taken out, and through the loudspeaker.
import { type AudioPlayer, createAudioPlayer } from 'expo-audio';
import { File, Paths } from 'expo-file-system';
import type { Prepare } from './service';

const BEGINS = 3000, LATE = 3000; // so long a sound may take to begin, and to say that it has ended

// Each sound has a player of its own, and it is made while the one before is heard. One player for all takes the next
// sound a moment later than it plays: iOS then plays the end of the last one again, stops there, and the next is never heard.
let last: AudioPlayer | null = null, count = 0; // the one that began last. It stays until another one plays: without any, iOS ends the session, and with it the ear
const release = (player: AudioPlayer | null) => { try { player?.release(); } catch { /* it is gone */ } };

export const prepare: Prepare = ({ bytes, kind, seconds }, rate) => {
  const file = new File(Paths.cache, `agenity-says-${Date.now()}-${++count}.${kind}`);
  const forget = () => { try { if (file.exists) file.delete(); } catch { /* the phone empties this folder itself */ } };
  let player: AudioPlayer;
  try {
    file.create();
    file.write(bytes);
    player = createAudioPlayer(file.uri, { keepAudioSessionActive: true, allowsExternalPlayback: false });
    player.setPlaybackRate(rate);
  } catch { forget(); return null; }
  return {
    drop() { release(player); forget(); },
    play() {
      let stop = () => {};
      const heard = new Promise<boolean>((resolve) => {
        const timers: ReturnType<typeof setTimeout>[] = [];
        let over = false;
        const end = (was: boolean) => {
          if (over) return;
          over = true;
          for (const t of timers) clearTimeout(t);
          news.remove();
          try { player.pause(); player.replace(null); } catch { /* it plays nothing */ } // what stays in it goes on when the app comes back
          forget();
          resolve(was);
        };
        const news = player.addListener('playbackStatusUpdate', (s) => { if (s.error) end(false); else if (s.didJustFinish) end(true); });
        stop = () => end(true);
        try {
          player.play();
          if (last !== player) release(last);
          last = player;
          timers.push(setTimeout(() => { if (!(player.currentTime > 0)) end(false); }, BEGINS));
          timers.push(setTimeout(() => end(true), (seconds / rate) * 1000 + BEGINS + LATE)); // a call has stopped it, or the headphones are out
        } catch { end(false); }
      });
      return { heard, stop: () => stop() };
    },
  };
};
