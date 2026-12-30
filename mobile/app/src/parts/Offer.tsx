// The app asks once whether it should tell the person of new messages while it is closed.
import { useState } from 'react';
import { Text, View } from 'react-native';
import { useLiked } from '../liked';
import { tellMe, useApp, wouldTell } from '../store';
import { styles } from '../theme';
import { Button } from './basics';

const useStyles = styles((c) => ({
  all: { margin: 16, marginBottom: 8, padding: 16, gap: 12, borderRadius: 18, backgroundColor: c.card },
  head: { color: c.text, fontSize: 17, fontWeight: '600' }, text: { color: c.quiet, fontSize: 15, lineHeight: 21 }, wrong: { color: c.bad, fontSize: 15, lineHeight: 21 },
  row: { flexDirection: 'row', gap: 10 }, one: { flex: 1 },
}));
export function Offer() {
  const s = useStyles(), tells = useLiked().tells;
  const would = useApp((a) => a.line.state === 'up' && wouldTell(a.chats, tells));
  const [wrong, setWrong] = useState(''), [busy, setBusy] = useState(false);
  if (!would) return null;
  async function say(on: boolean) { setBusy(true); try { await tellMe(on); } catch (e) { setWrong(e instanceof Error ? e.message : String(e)); } setBusy(false); }
  return (
    <View style={s.all} testID="offer">
      <Text style={s.head}>Shall I tell you when an agent writes?</Text>
      <Text style={s.text}>Also while the app is closed. You can answer right in the note.</Text>
      {wrong ? <Text style={s.wrong} role="alert">{wrong}</Text> : null}
      <View style={s.row}><View style={s.one}><Button title="Yes, tell me" disabled={busy} onPress={() => say(true)} /></View><View style={s.one}><Button title="Not now" kind="second" disabled={busy} onPress={() => say(false)} /></View></View>
    </View>
  );
}
