// Picture: what somebody has shown, over the line. It is small first; a tap shows it so large that one can read what stands on
// it, and it moves under the finger.
//
//   path    where Agenity has it, below /api/v1
//   label   what it shows, for who does not see it
import { useEffect, useState } from 'react';
import { Image, Pressable, ScrollView, useWindowDimensions } from 'react-native';
import b from '../../../../web/src/words/board.js';
import { picture } from '../store';
import { SIZE, SPACE, styles } from '../theme';
import { Text } from './Text';
import { Waiting } from './Waiting';

const SMALL = 280;
const useStyles = styles((c) => ({ frame: { borderWidth: 1, borderColor: c.line, alignSelf: 'flex-start', marginTop: SPACE[2] } }));
export function Picture({ path, label }: { path: string; label: string }) {
  const s = useStyles(), wide = useWindowDimensions().width - 2 * SIZE.side - 2;
  const [is, set] = useState<{ uri: string; width: number; height: number } | null>(null), [gone, setGone] = useState(false), [large, enlarge] = useState(false);
  useEffect(() => {
    let here = true;
    const no = () => { if (here) setGone(true); };
    picture(path).then((uri) => Image.getSize(uri, (width, height) => { if (here && width && height) set({ uri, width, height }); else no(); }, no), no);
    return () => { here = false; };
  }, [path]);
  if (gone) return <Text of="small" soft>{b.noPicture}</Text>;
  if (!is) return <Waiting what={label} rows={2} />;
  const fits = Math.min(wide / is.width, SMALL / is.height), scale = large ? Math.max(fits, Math.min(1, (2.5 * wide) / is.width)) : fits;
  const one = (
    <Pressable role="button" aria-label={label} aria-expanded={large} onPress={() => enlarge(!large)} style={s.frame} testID="picture">
      <Image source={{ uri: is.uri }} style={{ width: is.width * scale, height: is.height * scale }} />
    </Pressable>
  );
  return large ? <ScrollView horizontal>{one}</ScrollView> : one;
}
