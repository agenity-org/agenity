// An agent that is gone: what it did, made and used, and what is known of it. One that is there has its conversation first (chat/[name].tsx).
import { useLocalSearchParams, useRouter } from 'expo-router';
import { View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import a from '../../../../../web/src/words/agents.js';
import frame from '../../../../../web/src/words/frame.js';
import t from '../../../../../web/src/words/team.js';
import { Head } from '../../parts/Head';
import { LineNote, Under } from '../../parts/LineNote';
import { One, type Part } from '../../parts/One';
import { Tabs } from '../../parts/Tabs';
import { useDid } from '../../past';
import { SPACE, styles } from '../../theme';
import home from '../../words/home.js';

const useStyles = styles((c) => ({ paper: { flex: 1, backgroundColor: c.ground }, tabs: { paddingVertical: SPACE[2] }, in: { flex: 1 } }));
const PARTS: Part[] = ['steps', 'results', 'record'];
export default function Agent() {
  const s = useStyles(), router = useRouter(), edge = useSafeAreaInsets(), { id, part: asked } = useLocalSearchParams<{ id: string; part?: Part }>(), got = useDid(id), is = got.is?.agent;
  const part = PARTS.find((one) => one === asked) ?? 'steps', title = is?.name || (got.status === 404 ? t.one.gone : frame.agentsHere);
  return (
    <View style={[s.paper, { paddingBottom: edge.bottom }]}>
      <Head title={title} more={is ? [is.team ? home.called(is.team) : '', is.kind !== 'agent' ? (t.kinds as Record<string, string>)[is.kind] : ''].filter(Boolean).join(' · ') : undefined} />
      <View style={s.tabs}><Tabs label={title} options={PARTS.map((one) => ({ id: one, label: a.tabs[one] }))} value={part} onchange={(one) => router.setParams({ part: one })} /></View>
      <LineNote />
      <Under><View style={s.in}><One got={got} part={part} /></View></Under>
    </View>
  );
}
