// PastBar: the top of a place. While the app shows a moment that is over it says which one, and has the way back to now, as
// the page's (web/src/components/state/PastBar.svelte). Otherwise it is only the room that the phone keeps for itself.
//
//   over    the colour of what comes under it
//   says    what holds in this place, where it does not go back in time
import { View, type ColorValue } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import t from '../../../../web/src/words/state.js';
import { backToNow, useMoment } from '../moment';
import { On, SIZE, SPACE, styles } from '../theme';
import { Button } from './Button';
import { Text } from './Text';

const useStyles = styles((c) => ({ bar: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', columnGap: SPACE[3], rowGap: SPACE[1], paddingHorizontal: SIZE.side, paddingBottom: SPACE[1], backgroundColor: c.ground }, words: { flexShrink: 1, flexGrow: 1, flexBasis: 160 } }));
export function PastBar({ over, says }: { over: ColorValue; says?: string }) {
  const s = useStyles('red'), at = useMoment(), top = useSafeAreaInsets().top;
  if (!at) return <View style={{ height: top, backgroundColor: over }} />;
  return (
    <On surface="red">
      <View style={[s.bar, { paddingTop: top + SPACE[1] }]} testID="past-bar" role="status">
        <View style={s.words}><Text of="strong">{t.pastBar(at)}</Text><Text of="tiny">{says ?? t.pastReadOnly}</Text></View>
        <Button onPress={backToNow}>{t.backToNow}</Button>
      </View>
    </On>
  );
}
