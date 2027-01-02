// TicketRow: one ticket in a list: what kind it is, what it says, its points, and where it is. The whole row opens its sheet. As the
// page's at the width of a phone (web/src/components/board).
//
//   team    the project whose ticket it is
//   card    table.ts
//   comes   when it comes, where the head above it does not say that
import { useRouter } from 'expo-router';
import { Pressable, View } from 'react-native';
import { waitsForMe } from '../../../../web/src/lib/backlog.js';
import { whereIs } from '../../../../web/src/lib/whoHas.js';
import w from '../../../../web/src/words/board.js';
import { useCalled } from '../store';
import type { Ticket } from '../table';
import { SIZE, SPACE, styles } from '../theme';
import t from '../words/home.js';
import { KindSign } from './KindSign';
import { Text } from './Text';

const useStyles = styles((c) => ({
  row: { minHeight: SIZE.tap, paddingVertical: SPACE[2], flexDirection: 'row', alignItems: 'flex-start', gap: SPACE[2], borderBottomWidth: 1, borderBottomColor: c.line }, pressed: { backgroundColor: c.tint },
  kind: { width: 22, paddingTop: 2 }, words: { flex: 1, minWidth: 0, gap: 2 }, mine: { color: c.red },
}));
/** What one hears of it, and what opens it: the same for each list of tickets. */
export function useOpens(team: string) {
  const router = useRouter();
  return (number: number) => router.push({ pathname: '/ticket', params: { team, number } });
}
export function TicketRow({ team, card, comes }: { team: string; card: Ticket; comes?: string }) {
  const s = useStyles(), called = useCalled(), opens = useOpens(team), mine = waitsForMe(card) as boolean, where = whereIs(card, called, t.called, comes) as string;
  return (
    <Pressable role="button" testID="ticket-row" onPress={() => opens(card.number)} style={({ pressed }) => [s.row, pressed && s.pressed]}>
      <View style={s.kind}><KindSign kind={card.kind} /></View>
      <View style={s.words}>
        <Text of="strong" numberOfLines={3}>{card.title || w.ticket(card.number)} <Text of="small" soft>#{card.number}</Text></Text>
        {where ? <Text of={mine ? 'strong' : 'small'} soft={!mine} style={mine && s.mine}>{where}</Text> : null}
      </View>
      <Text of="strong" soft={card.guessed} aria-label={card.guessed ? w.noSize : w.points(card.points)}>{card.guessed ? '–' : w.say(card.points)}</Text>
    </Pressable>
  );
}
