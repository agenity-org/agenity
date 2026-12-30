import { useEffect, useState } from 'react';
import { liked, useLiked } from '../../../liked';
import { languageName, phoneLanguage } from '../../../names';
import { Pick, type Choice } from '../../../parts/Pick';
import { phoneVoice } from '../../../voice/phone';
import { say, useService, voiceName, who } from '../../../voice/service';
import { w } from '../../../words';

export default function Voice() {
  const is = useLiked();
  const [all, setAll] = useState<Choice[] | null>(null), natural = who('speak', useService()).voices;
  useEffect(() => {
    const mine = (is.language || phoneLanguage()).slice(0, 2).toLowerCase();
    phoneVoice.voices().then((voices) => setAll([{ id: '', name: w.settings.asPhone },
      ...voices.filter((v) => v.language.toLowerCase().startsWith(mine)).sort((a, b) => Number(b.good) - Number(a.good) || a.name.localeCompare(b.name, undefined, { numeric: true })).map((v) => ({ id: v.id, name: v.name, more: `${languageName(v.language)}${v.good ? ` · ${w.settings.better}` : ''}` }))]));
  }, []);
  const hear = () => { say(w.settings.sample, ''); };
  if (natural) return <Pick all={natural.map((id) => ({ id, name: voiceName(id) }))} is={natural.includes(is.natural) ? is.natural : natural[0]} none={w.settings.oneVoice} onpick={(voice) => { liked.set({ natural: voice }); hear(); }} />;
  return <Pick all={all} is={is.voice} none="" onpick={(voice) => { liked.set({ voice }); hear(); }} />;
}
