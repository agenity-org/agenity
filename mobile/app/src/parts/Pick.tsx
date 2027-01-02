// One of many, with a field to find it.
import { useRouter } from 'expo-router';
import { useState } from 'react';
import { FlatList, TextInput, View } from 'react-native';
import { LETTER, ROUND, SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { Icon } from './Icon';
import { Row } from './Row';
import { Text } from './Text';

const useStyles = styles((c) => ({
  field: { ...LETTER.text, marginVertical: SPACE[4], minHeight: SIZE.tap, borderWidth: 1, borderColor: c.edge, borderRadius: ROUND['round-s'], paddingHorizontal: SPACE[3], paddingVertical: SPACE[2], color: c.ink },
  all: { paddingHorizontal: SIZE.side, paddingBottom: 110 }, line: { height: 1, backgroundColor: c.line }, none: { paddingVertical: SPACE[5] },
}));
export type Choice = { id: string; name: string; more?: string };
export function Pick({ all, is, onpick, none }: { all: Choice[] | null; is: string; onpick(id: string): void; none: string }) {
  const s = useStyles(), router = useRouter();
  const [find, setFind] = useState('');
  const want = find.trim().toLowerCase();
  const shown = (all ?? []).filter((c) => !want || `${c.name} ${c.more ?? ''}`.toLowerCase().includes(want));
  return (
    <FlatList data={shown} keyExtractor={(c) => c.id} contentInsetAdjustmentBehavior="automatic" keyboardShouldPersistTaps="handled" contentContainerStyle={s.all} ItemSeparatorComponent={() => <View style={s.line} />}
      ListHeaderComponent={(all?.length ?? 0) > 12 ? <TextInput style={s.field} value={find} onChangeText={setFind} placeholder={w.pick.find} placeholderTextColor={s.c.soft} cursorColor={s.c.ink} selectionColor={s.c.sea} aria-label={w.pick.find} autoCorrect={false} /> : undefined}
      ListEmptyComponent={all ? <Text soft style={s.none}>{want ? w.pick.nothing : none}</Text> : undefined}
      renderItem={({ item }) => <Row title={item.name} more={item.more} role="radio" aria-checked={item.id === is} onPress={() => { onpick(item.id); router.back(); }} tail={item.id === is ? <Icon name="check" size={22} color={s.c.ink} /> : undefined} />} />
  );
}
