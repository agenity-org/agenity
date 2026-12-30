// The app is closed until the phone knows whose hand it is in.
import * as auth from 'expo-local-authentication';
import { useEffect } from 'react';
import { View } from 'react-native';
import { SPACE, styles } from '../theme';
import { w } from '../words';
import { Button } from './Button';
import { Icon } from './Icon';
import { Text } from './Text';

export const canLock = async () => (await auth.getEnrolledLevelAsync()) !== auth.SecurityLevel.NONE;
export const itsMe = async () => (await auth.authenticateAsync({ promptMessage: w.lock.ask })).success;

const useStyles = styles((c) => ({
  all: { position: 'absolute', top: 0, right: 0, bottom: 0, left: 0, backgroundColor: c.ground, alignItems: 'center', justifyContent: 'center', gap: SPACE[4], padding: SPACE[5] },
  middle: { alignSelf: 'center' }, words: { textAlign: 'center' },
}));
export function Cover() { const s = useStyles(); return <View style={s.all}><Icon name="lock" size={40} color={s.c.soft} /></View>; }
export function Locked({ onopen }: { onopen(): void }) {
  const s = useStyles();
  const ask = async () => { if (await itsMe().catch(() => false)) onopen(); };
  useEffect(() => { ask(); }, []);
  return <View style={s.all} aria-modal><Icon name="lock" size={40} color={s.c.soft} /><Text of="title" style={s.words}>{w.lock.locked}</Text><View style={s.middle}><Button full onPress={ask}>{w.lock.open}</Button></View></View>;
}
