// The app asks once whether it should tell the person of new messages while it is closed.
import { useState } from 'react';
import { View } from 'react-native';
import { closed } from '../closed';
import { useLiked } from '../liked';
import { tellMe, useApp, wouldTell } from '../store';
import { SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { Button } from './Button';
import { Card } from './Card';
import { Text } from './Text';

const useStyles = styles(() => ({ all: { marginHorizontal: SIZE.side, marginVertical: SPACE[3] } }));
export function Offer() {
  const s = useStyles(), tells = useLiked().tells;
  const would = useApp((a) => a.line.state === 'up' && wouldTell(a.chats, tells));
  const [wrong, setWrong] = useState(''), [busy, setBusy] = useState(false);
  if (!would) return null;
  async function say(on: boolean) { setBusy(true); try { await tellMe(on); } catch (e) { setWrong(e instanceof Error ? e.message : String(e)); } setBusy(false); }
  return (
    <View style={s.all}>
      <Card ask title={w.offer.title} testID="offer" actions={<><Button full sun busy={busy} onPress={() => say(true)}>{w.offer.yes}</Button><Button disabled={busy} onPress={() => say(false)}>{w.offer.no}</Button></>}>
        <Text soft>{closed.atOnce ? w.offer.why : w.offer.seldom}</Text>
        {wrong ? <Text role="alert">{wrong}</Text> : null}
      </Card>
    </View>
  );
}
