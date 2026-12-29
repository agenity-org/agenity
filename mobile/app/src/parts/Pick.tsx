// One of many, with a field to find it.
import { useRouter } from 'expo-router';
import { useState } from 'react';
import { FlatList, Pressable, Text, TextInput, View } from 'react-native';
import { styles } from '../theme';
import { Icon } from './Icon';

const useStyles = styles((c) => ({
  field: { margin: 16, minHeight: 44, borderRadius: 14, paddingHorizontal: 14, backgroundColor: c.card, color: c.text, fontSize: 16 },
  row: { minHeight: 54, flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: 20, paddingVertical: 8, borderBottomWidth: 1, borderBottomColor: c.line },
  name: { color: c.text, fontSize: 16 }, more: { color: c.quiet, fontSize: 13, marginTop: 1 }, none: { color: c.quiet, fontSize: 16, textAlign: 'center', padding: 32 },
}));
export type Choice = { id: string; name: string; more?: string };
export function Pick({ all, is, onpick, none }: { all: Choice[] | null; is: string; onpick(id: string): void; none: string }) {
  const s = useStyles(), router = useRouter();
  const [find, setFind] = useState('');
  const want = find.trim().toLowerCase();
  const shown = (all ?? []).filter((c) => !want || `${c.name} ${c.more ?? ''}`.toLowerCase().includes(want));
  return (
    <FlatList data={shown} keyExtractor={(c) => c.id} contentInsetAdjustmentBehavior="automatic" keyboardShouldPersistTaps="handled" contentContainerStyle={{ paddingBottom: 110 }}
      ListHeaderComponent={(all?.length ?? 0) > 12 ? <TextInput style={s.field} value={find} onChangeText={setFind} placeholder="Find" placeholderTextColor={s.c.quiet} aria-label="Find" autoCorrect={false} /> : undefined}
      ListEmptyComponent={all ? <Text style={s.none}>{want ? 'Nothing has this name.' : none}</Text> : undefined}
      renderItem={({ item }) => (
        <Pressable role="radio" aria-checked={item.id === is} style={({ pressed }) => [s.row, pressed && { backgroundColor: s.c.card }]} onPress={() => { onpick(item.id); router.back(); }}>
          <View style={{ flex: 1 }}><Text style={s.name}>{item.name}</Text>{item.more ? <Text style={s.more}>{item.more}</Text> : null}</View>
          {item.id === is ? <Icon name="check" size={22} color={s.c.link} /> : null}
        </Pressable>
      )} />
  );
}
