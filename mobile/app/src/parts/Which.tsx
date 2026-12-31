// Which: the project that State, Board and Library show, and a way to another one where there are several. It is the one that
// Home shows; where Home shows all of them, it is the first.
import { Pressable, ScrollView, View } from 'react-native';
import { choose, useHome } from '../home';
import { projectsOf, useApp } from '../store';
import { SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { Dot } from './Badge';
import { Text } from './Text';

const useStyles = styles((c) => ({
  all: { gap: SPACE[2], paddingHorizontal: SIZE.side, paddingVertical: SPACE[2] },
  one: { minHeight: SIZE.tap, paddingHorizontal: SPACE[3], flexDirection: 'row', alignItems: 'center', gap: SPACE[2], borderWidth: SIZE.stroke, borderColor: c.ink }, on: { backgroundColor: c.ink }, onWords: { color: c.ground },
}));

/** The names of the projects, and the one that is shown. "" where there is none. */
export function useProject() {
  const chats = useApp((a) => a.chats), { home, project } = useHome();
  const names = home?.names?.filter(Boolean) ?? projectsOf(chats);
  return { names, team: project && names.includes(project) ? project : home && !home.all && home.name ? home.name : names[0] ?? '', known: !!home || !!chats };
}
/** A name in `needs` has a red dot: an agent of it needs the person. */
export function Which({ needs }: { needs?: Set<string> }) {
  const s = useStyles(), { names, team } = useProject();
  if (names.length < 2) return null;
  return (
    <View>
      <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={s.all} role="tablist" aria-label={w.places.which}>
        {names.map((n) => <Pressable key={n} role="tab" aria-selected={n === team} aria-label={needs?.has(n) ? `${n}, ${w.places.needsYou}` : undefined} style={[s.one, n === team && s.on]} onPress={() => { choose(n); }}><Text of="strong" style={n === team && s.onWords}>{n}</Text>{needs?.has(n) ? <Dot /> : null}</Pressable>)}
      </ScrollView>
    </View>
  );
}
