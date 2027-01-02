// The filter, opened: what one can choose in this place, one kind under the other, and the projects used last on top. As the
// page's (web/src/frame/Filter.svelte). kind: it begins with this one.
import { useLocalSearchParams, useRouter } from 'expo-router';
import { useState, type ReactNode } from 'react';
import { Pressable, TextInput, View } from 'react-native';
import { finds, MANY, PROJECT, shortcuts } from '../../../../web/src/lib/filter.js';
import t from '../../../../web/src/words/filter.js';
import { Badge } from '../parts/Badge';
import { Button } from '../parts/Button';
import { Empty } from '../parts/Empty';
import { Icon } from '../parts/Icon';
import { ProjectMark } from '../parts/ProjectMark';
import { Sheet } from '../parts/Sheet';
import { Text } from '../parts/Text';
import { clear, useKinds, useOffered, useUsed, type Option, type Whole } from '../filter';
import { feel } from '../feel';
import { useProject } from '../project';
import { LETTER, ROUND, SIZE, SPACE, styles } from '../theme';

type Found = { of: Whole; o?: Option; label: string };
const useStyles = styles((c) => ({
  field: { ...LETTER.text, minHeight: SIZE.tap, marginBottom: SPACE[2], borderWidth: 1, borderColor: c.edge, borderRadius: ROUND.round, paddingHorizontal: SPACE[3], paddingVertical: SPACE[2], color: c.ink },
  head: { paddingTop: SPACE[3], paddingBottom: SPACE[1], paddingHorizontal: 10 }, one: { minHeight: 48, flexDirection: 'row', alignItems: 'center', gap: SPACE[3], paddingHorizontal: 10, paddingVertical: SPACE[2], borderRadius: ROUND.round },
  on: { backgroundColor: c.tint }, name: { flexGrow: 1, flexShrink: 1, flexBasis: 0 }, says: { flexShrink: 1, maxWidth: '50%' }, foot: { marginTop: SPACE[3], alignItems: 'flex-start' },
}));

export default function Filter() {
  const s = useStyles(), router = useRouter(), begins = useLocalSearchParams<{ kind?: string }>().kind ?? '';
  const offer = useOffered(), { kinds, orders, fixed } = useKinds(offer), used = useUsed(), { project, names } = useProject();
  const [open, setOpen] = useState(begins), [text, write] = useState('');
  const kind = kinds.find((one) => one.id === open), shut = () => (router.canGoBack() ? router.back() : router.replace('/home'));
  const takes = (of: Whole, id: string) => { feel.tap(); of.take(id); shut(); };
  const { first } = shortcuts(used.filter((name) => names.includes(name)), [], project) as { first: string[] };
  const found = finds(text, kinds, orders, kind) as Found[], any = kinds.some((of) => of.chosen && !(of.id === PROJECT && fixed));
  const head = (says: string) => <Text of="small" soft role="heading" style={s.head}>{says}</Text>;
  const row = (key: string, says: string, on: boolean, press: () => void, { lead, tail, more }: { lead?: ReactNode; tail?: ReactNode; more?: string } = {}) => (
    <Pressable key={key} role="button" aria-pressed={tail ? undefined : on} aria-label={more ? `${says}, ${more}` : undefined} testID="filter-row" onPress={press} style={({ pressed }) => [s.one, (on || pressed) && s.on]}>
      {lead}<Text of={on ? 'strong' : 'text'} style={s.name}>{says}</Text>{more ? <Text of="small" soft numberOfLines={1} style={s.says}>{more}</Text> : null}{tail}{on && !tail ? <Icon name="check" size={20} color={s.c.ink} /> : null}
    </Pressable>
  );
  const option = (of: Whole, o: Option, says = o.label) => row(`${of.id} ${o.id}`, says, o.id === of.value, () => takes(of, o.id), { lead: of.id === PROJECT ? o.id ? <ProjectMark name={o.id} /> : <Icon name="project" size={18} color={s.c.soft} /> : undefined, tail: o.count && o.id !== of.value ? of.id === PROJECT ? <Badge count={o.count} /> : <Text of="small" soft>{o.count}</Text> : undefined });
  const field = !kind || kind.word || kind.options.length > MANY;
  return (
    <Sheet title={kind ? kind.word ? t.word : kind.label : t.name} onclose={shut}>
      <View testID="filter-list">
        {open && !begins ? <Button sign="back" onPress={() => { setOpen(''); write(''); }}>{t.back}</Button> : null}
        {field ? (
          <TextInput style={s.field} value={text} onChangeText={write} placeholder={kind ? kind.word ? t.word : t.findIn(kind.label) : t.find} placeholderTextColor={s.c.soft} cursorColor={s.c.ink} selectionColor={s.c.sea}
            aria-label={kind ? kind.word ? t.word : t.findIn(kind.label) : t.find} autoCorrect={false} autoCapitalize="none" returnKeyType="done" onSubmitEditing={() => { if (kind?.word) takes(kind, text.trim()); }} />
        ) : null}
        {text.trim() && !kind?.word ? (
          found.length ? found.map(({ of, o, label }) => (o ? option(of, o, label) : row(of.id, label, false, () => { setOpen(of.id); write(''); }, { tail: <Icon name="next" size={18} color={s.c.soft} /> }))) : <Empty title={t.none} />
        ) : kind ? kind.options.map((o) => (kind.id === PROJECT && fixed && !o.id ? null : option(kind, o))) : (
          <>
            {first.length ? <>{head(t.lastUsed)}{first.map((name) => { const of = kinds[0], o = of.options.find((one) => one.id === name); return o ? option(of, o) : null; })}</> : null}
            {head(t.filterBy)}
            {kinds.map((of) => row(of.id, of.word ? t.word : of.label, false, () => { setOpen(of.id); write(''); }, { more: of.says, tail: <Icon name="next" size={18} color={s.c.soft} /> }))}
            {orders.map((of) => <View key={of.id}>{head(t.order)}{of.options.map((o) => option(of, o))}</View>)}
            {any ? <View style={s.foot}><Button onPress={() => { feel.tap(); clear({ ...offer, one: fixed }); shut(); }}>{t.clear}</Button></View> : null}
          </>
        )}
      </View>
    </Sheet>
  );
}
