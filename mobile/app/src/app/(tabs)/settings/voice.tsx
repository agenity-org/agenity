import { useEffect, useState } from 'react';
import { liked, useLiked } from '../../../liked';
import { languageName, phoneLanguage } from '../../../names';
import { Pick, type Choice } from '../../../parts/Pick';
import { phoneVoice } from '../../../voice/phone';

export default function Voice() {
  const is = useLiked();
  const [all, setAll] = useState<Choice[] | null>(null);
  useEffect(() => {
    const mine = (is.language || phoneLanguage()).slice(0, 2).toLowerCase();
    phoneVoice.voices().then((voices) => setAll([{ id: '', name: 'As this phone' },
      ...voices.filter((v) => v.language.toLowerCase().startsWith(mine)).sort((a, b) => Number(b.good) - Number(a.good) || a.name.localeCompare(b.name, undefined, { numeric: true })).map((v) => ({ id: v.id, name: v.name, more: `${languageName(v.language)}${v.good ? ' · better quality' : ''}` }))]));
  }, []);
  function pick(voice: string) {
    liked.set({ voice });
    phoneVoice.say('Hello, this is how I sound.', { language: is.language, voice, rate: is.rate, deeper: false });
  }
  return <Pick all={all} is={is.voice} none="" onpick={pick} />;
}
