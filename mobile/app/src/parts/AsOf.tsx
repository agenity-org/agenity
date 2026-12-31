// AsOf: what stands here is what the phone knew before it was started. It says from when that is, until Agenity has answered.
//
//   at   when it came
import { View } from 'react-native';
import t from '../../../../web/src/words/home.js';
import { whenWas } from '../said';
import { useApp } from '../store';
import { SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { Text } from './Text';

const useStyles = styles((c) => ({ all: { paddingHorizontal: SIZE.side, paddingVertical: SPACE[2], backgroundColor: c.tint } }));
export function AsOf({ at }: { at: number }) {
  const s = useStyles(), comes = useApp((a) => a.line.state === 'calling' || a.line.state === 'up');
  return <View style={s.all}><Text of="small" role="status" testID="as-of">{`${t.notNew(whenWas(new Date(at).toISOString()))}.${comes ? ` ${w.places.comes}` : ''}`}</Text></View>;
}
