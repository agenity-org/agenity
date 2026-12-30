import { useEffect, useState } from 'react';
import { liked, useLiked } from '../../../liked';
import { languageName, phoneLanguage } from '../../../names';
import { Pick, type Choice } from '../../../parts/Pick';
import { phoneVoice } from '../../../voice/phone';
import { say, useService, voiceName, whoSpeaks } from '../../../voice/service';

export default function Voice() {
  const is = useLiked();
  const [all, setAll] = useState<Choice[] | null>(null), natural = whoSpeaks(useService()).voices;
  useEffect(() => {
    const mine = (is.language || phoneLanguage()).slice(0, 2).toLowerCase();
    phoneVoice.voices().then((voices) => setAll([{ id: '', name: 'As this phone' },
      ...voices.filter((v) => v.language.toLowerCase().startsWith(mine)).sort((a, b) => Number(b.good) - Number(a.good) || a.name.localeCompare(b.name, undefined, { numeric: true })).map((v) => ({ id: v.id, name: v.name, more: `${languageName(v.language)}${v.good ? ' · better quality' : ''}` }))]));
  }, []);
  const hear = () => { say('Hello, this is how I sound.', ''); };
  if (natural) return <Pick all={natural.map((id) => ({ id, name: voiceName(id) }))} is={natural.includes(is.natural) ? is.natural : natural[0]} none="It has only one voice." onpick={(voice) => { liked.set({ natural: voice }); hear(); }} />;
  return <Pick all={all} is={is.voice} none="" onpick={(voice) => { liked.set({ voice }); hear(); }} />;
}
