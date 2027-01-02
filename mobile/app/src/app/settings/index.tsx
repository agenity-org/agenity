// This phone: its line to Agenity, the way out, the lock, and which app this is.
import Constants from 'expo-constants';
import { useEffect, useState } from 'react';
import { Alert, Linking, Platform, ScrollView } from 'react-native';
import { useLiked } from '../../liked';
import { Group } from '../../parts/Group';
import { canLock, itsMe } from '../../parts/Locked';
import { Row, Rows } from '../../parts/Row';
import { OnOff } from '../../parts/Switch';
import { useAgenity } from '../../reads';
import { leave, lockApp, useApp } from '../../store';
import { BELOW } from '../../theme';
import { w } from '../../words';

const SOURCE = 'https://github.com/agenity-org/agenity';

export default function ThisPhone() {
  const is = useLiked(), line = useApp((a) => a.line), about = useAgenity(), [locks, setLocks] = useState(false);
  useEffect(() => { canLock().then(setLocks, () => {}); }, []);
  async function lock(on: boolean) { if (await itsMe().catch(() => false)) lockApp(on); }
  function disconnect() {
    const go = async () => { await leave(); };
    if (Platform.OS === 'web') return void go();
    Alert.alert(w.settings.sure, w.settings.sureWhy, [{ text: w.settings.keep, style: 'cancel' }, { text: w.settings.disconnect, style: 'destructive', onPress: go }]);
  }
  return (
    <ScrollView contentInsetAdjustmentBehavior="automatic" contentContainerStyle={BELOW}>
      <Group top title={w.settings.yours} foot={line.state === 'away' ? line.why : w.settings.line}>
        <Rows>
          <Row title={w.settings.states[line.state]} tail={about?.version ? w.settings.version(about.version.replace(/^v/, '')) : undefined} />
          {about?.name ? <Row title={w.settings.thisPhone} tail={about.name} /> : null}
          <Row title={w.settings.leave} danger onPress={disconnect} />
        </Rows>
      </Group>

      {locks ? (
        <Group title={w.settings.lock} foot={w.settings.lockWhy}>
          <Rows><Row title={Platform.OS === 'ios' ? w.settings.lockFace : w.settings.lockFinger} tail={<OnOff label={w.settings.lockLabel} value={is.lock} onchange={lock} />} /></Rows>
        </Group>
      ) : null}

      <Group title={w.settings.about}>
        <Rows><Row title={w.settings.app} tail={Constants.expoConfig?.version ?? ''} /><Row title={w.settings.source} role="link" onPress={() => { Linking.openURL(SOURCE).catch(() => {}); }} /></Rows>
      </Group>
    </ScrollView>
  );
}
