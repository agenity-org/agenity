// Glance: how something looks that an agent made, as a small picture for the eye alone. A picture was made small by Agenity, a table shows
// its first rows, a text how it begins, and where there is nothing to see stands its sign. As the page's (web/src/components/library),
// but a page that an agent made is not drawn: the app runs nothing of it.
import { useEffect, useState } from 'react';
import { Image, useWindowDimensions, View, type ImageStyle } from 'react-native';
import { pictureAt, signOf, unmarked, type Artifact } from '../artifacts';
import { picture } from '../store';
import { LETTER, SPACE, styles } from '../theme';
import { Icon } from './Icon';
import { Text } from './Text';

const HIGH = 132, CELLS = 2;
const useStyles = styles((c) => ({
  all: { height: HIGH, overflow: 'hidden', backgroundColor: c.tint }, in: { padding: SPACE[2] }, sign: { flex: 1, alignItems: 'center', justifyContent: 'center' },
  table: { margin: SPACE[2], borderWidth: 1, borderColor: c.line, borderRadius: 6, backgroundColor: c.ground, overflow: 'hidden' }, row: { flexDirection: 'row' }, under: { borderTopWidth: 1, borderTopColor: c.line }, cell: { flex: 1, minWidth: 0, paddingVertical: 2, paddingHorizontal: 6 },
}));
export function Glance({ a }: { a: Artifact }) {
  const s = useStyles(), look = a.look ?? {}, lines = Math.max(1, Math.floor((HIGH - 2 * SPACE[2]) / (LETTER.tiny.lineHeight * useWindowDimensions().fontScale)));
  const [is, set] = useState<{ uri: string; style: ImageStyle } | null>(null), path = look.picture ? pictureAt(a.id, a.version) : '';
  useEffect(() => {
    set(null);
    if (!path) return;
    let here = true;
    // One that is high is shown from its top on.
    picture(path).then((uri) => Image.getSize(uri, (width, height) => { if (here && width && height) set({ uri, style: height > width ? { width: '100%', aspectRatio: width / height } : { width: '100%', height: '100%' } }); }, () => {}), () => {}); // its sign stands there then
    return () => { here = false; };
  }, [path]);
  const words = unmarked(look.words ?? '').trim(), rows = look.rows?.filter((row) => row.length) ?? [];
  return (
    <View style={s.all} aria-hidden importantForAccessibility="no-hide-descendants">
      {is ? <Image source={{ uri: is.uri }} resizeMode="cover" style={is.style} />
        : rows.length ? <View style={s.table}>{rows.slice(0, lines - 1 || 1).map((row, i) => <View key={i} style={[s.row, i > 0 && s.under]}>{Array.from({ length: Math.min(CELLS, Math.max(...rows.map((r) => r.length))) }, (_, k) => <View key={k} style={s.cell}><Text of="tiny" numberOfLines={1}>{row[k] ?? ''}</Text></View>)}</View>)}</View>
        : words ? <View style={s.in}><Text of="tiny" soft numberOfLines={lines}>{words}</Text></View>
        : <View style={s.sign}><Icon name={signOf(a.kind)} size={34} color={s.c.soft} /></View>}
    </View>
  );
}
