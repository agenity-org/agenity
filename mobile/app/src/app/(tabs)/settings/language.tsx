import { useEffect, useState } from 'react';
import { liked, useLiked } from '../../../liked';
import { languageName, phoneLanguage } from '../../../names';
import { Pick, type Choice } from '../../../parts/Pick';
import { phoneEar } from '../../../voice/phone';
import { w } from '../../../words';

export default function Language() {
  const is = useLiked();
  const [all, setAll] = useState<Choice[] | null>(null);
  useEffect(() => {
    phoneEar.languages().then((codes) => setAll([{ id: '', name: w.settings.asPhone, more: languageName(phoneLanguage()) },
      ...codes.map((c) => ({ id: c, name: languageName(c), more: languageName(c, phoneLanguage()) })).sort((a, b) => a.name.localeCompare(b.name))]));
  }, []);
  return <Pick all={all} is={is.language} none="" onpick={(language) => liked.set({ language, ...(language !== is.language ? { voice: '' } : {}) })} />;
}
