// The app is closed until the phone knows whose hand it is in.
import * as auth from 'expo-local-authentication';
import { useEffect } from 'react';
import { Text, View } from 'react-native';
import { styles } from '../theme';
import { Button } from './basics';
import { Icon } from './Icon';

export const canLock = async () => (await auth.getEnrolledLevelAsync()) !== auth.SecurityLevel.NONE;
export const itsMe = async () => (await auth.authenticateAsync({ promptMessage: 'Open Agenity' })).success;

const useStyles = styles((c) => ({
  all: { position: 'absolute', top: 0, right: 0, bottom: 0, left: 0, backgroundColor: c.ground, alignItems: 'center', justifyContent: 'center', gap: 18, padding: 32 },
  text: { color: c.text, fontSize: 20, fontWeight: '600' },
}));
export function Cover() { const s = useStyles(); return <View style={s.all}><Icon name="lock" size={40} color={s.c.quiet} /></View>; }
export function Locked({ onopen }: { onopen(): void }) {
  const s = useStyles();
  const ask = async () => { if (await itsMe().catch(() => false)) onopen(); };
  useEffect(() => { ask(); }, []);
  return <View style={s.all} aria-modal><Icon name="lock" size={40} color={s.c.quiet} /><Text style={s.text}>Agenity is locked</Text><Button title="Open" onPress={ask} /></View>;
}
