// Voice: who hears this person, who reads to them, and how that sounds on this phone.
import { useRouter } from 'expo-router';
import { useEffect, useState } from 'react';
import { ScrollView } from 'react-native';
import { liked, useLiked } from '../../liked';
import { languageName } from '../../names';
import { Group } from '../../parts/Group';
import { Row, Rows } from '../../parts/Row';
import { Switch } from '../../parts/Switch';
import { useApp } from '../../store';
import { BELOW } from '../../theme';
import { phoneVoice } from '../../voice/phone';
import { askService, useService, voiceName, who } from '../../voice/service';
import { w } from '../../words';

export default function Speech() {
  const router = useRouter(), is = useLiked(), up = useApp((a) => a.line.state === 'up'), [voice, setVoice] = useState('');
  useEffect(() => { if (up) askService(); }, [up]);
  useEffect(() => { phoneVoice.voices().then((all) => setVoice(all.find((v) => v.id === is.voice)?.name ?? '')); }, [is.voice]);
  const service = useService(), speaks = who('speak', service), listens = who('listen', service);
  const its = speaks.voices && voiceName(speaks.voices.includes(is.natural) ? is.natural : speaks.voices[0]);
  return (
    <ScrollView contentInsetAdjustmentBehavior="automatic" contentContainerStyle={BELOW}>
      <Group top foot={[listens.why, speaks.why].filter(Boolean).join(' ') || undefined}>
        <Rows label={w.settings.voice}>
          <Row title={w.settings.listens} more={listens.name} />
          <Row title={w.settings.speaks} more={speaks.name} />
          <Row title={w.settings.language} tail={is.language ? languageName(is.language) : w.settings.asPhone} onPress={() => router.push('/settings/language')} />
          <Row title={w.settings.voice} tail={(its ?? voice) || (speaks.voices ? w.settings.usual : w.settings.asPhone)} onPress={() => router.push('/settings/voice')} />
          <Row title={w.settings.speed}><Switch label={w.settings.speed} options={w.settings.speeds} value={is.rate} onchange={(rate) => liked.set({ rate })} /></Row>
        </Rows>
      </Group>
    </ScrollView>
  );
}
