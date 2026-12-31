// Why the phone does not listen, and the way out that helps. What passes by itself is only told; what needs the person is a Trouble.
import { Linking, Platform, View } from 'react-native';
import { useLiked } from '../liked';
import { languageName, phoneLanguage } from '../names';
import { SPACE, styles } from '../theme';
import { passes, type Lack } from '../voice/lack';
import { w } from '../words';
import { Button } from './Button';
import { Text } from './Text';
import { Trouble } from './Trouble';

const useStyles = styles((c) => ({ all: { gap: SPACE[2], padding: SPACE[4], backgroundColor: c.tint }, actions: { flexDirection: 'row', flexWrap: 'wrap', gap: SPACE[2], marginTop: SPACE[1] } }));
export function Missing({ what, onagain, onwrite, onlanguage }: { what: Lack; onagain(): void; onwrite(): void; onlanguage(): void }) {
  const s = useStyles(), language = useLiked().language || phoneLanguage();
  const title = w.hearing.title(what, languageName(language, 'en')), why = w.hearing.why(what, Platform.OS !== 'android');
  const write = <Button onPress={onwrite}>{w.hearing.write}</Button>;
  if (passes(what)) return <View style={s.all} role="status"><Text of="name">{title}</Text><Text soft>{why}</Text><View style={s.actions}>{write}</View></View>;
  return (
    <Trouble title={title} why={why} actions={
      <>
        {what === 'forbidden' ? <Button full onPress={() => { Linking.openSettings().catch(() => {}); }}>{w.hearing.settings}</Button>
          : what === 'language' ? <Button full onPress={onlanguage}>{w.hearing.language}</Button>
          : <Button full onPress={onagain}>{w.hearing.again}</Button>}
        {write}
      </>
    } />
  );
}
