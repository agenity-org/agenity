// For the tests of the screens in a browser: what would be heard. Their stand-in writes the words into the sound.
import { test } from './phone';
import type { Prepare } from './service';

export const prepare: Prepare = ({ bytes, seconds }, rate) => ({
  drop() {},
  play() {
    const v = new DataView(bytes.buffer, bytes.byteOffset, bytes.length), long = v.getUint32(40, true), data = 44 + long + (long % 2);
    let most = 0;
    for (let at = data + 8; at + 1 < bytes.length; at += 2) most = Math.max(most, Math.abs(v.getInt16(at, true)) / 32768);
    test.played.push({ text: new TextDecoder().decode(bytes.subarray(44, 44 + long)), whole: v.getUint32(4, true) === bytes.length - 8 && v.getUint32(data + 4, true) === bytes.length - data - 8, loud: most > 0.1, seconds, rate });
    if (test.mute > 0) { test.mute--; return { heard: Promise.resolve(false), stop() {} }; }
    let stop = () => {};
    const heard = new Promise<boolean>((resolve) => { test.speaks = true; stop = () => { test.speaks = false; resolve(true); }; test.ends = stop; });
    return { heard, stop: () => stop() };
  },
});
