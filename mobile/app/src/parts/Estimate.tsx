// Estimate: the tickets without points, and those whose size agents have said alone, with what each of them has (docs/adr/0067). On a
// phone one reads it, and the cards of the agents with their reasons stand in the sheet of the ticket.
import { View } from 'react-native';
import w from '../../../../web/src/words/board.js';
import { chosen, type Table, type Ticket } from '../table';
import { SIZE, SPACE, styles } from '../theme';
import { List } from './Backlog';
import { Empty } from './Empty';
import { Part } from './Part';

const FEW = 14;
const useStyles = styles(() => ({ none: { margin: SIZE.side, marginTop: SPACE[3] } }));
export const unsized = (table: Table) => chosen(table.cards, { show: 'unsized' });
export function Estimate({ team, table }: { team: string; table: Table }) {
  const s = useStyles(), waits = unsized(table), dealt = chosen(table.cards, {}).filter((c) => c.dealt);
  const list = (title: string, cards: Ticket[]) => (cards.length ? <Part title={title} count={w.say(cards.length)}><List team={team} cards={cards} few={FEW} /></Part> : null);
  return (
    <View testID="estimate">
      {waits.length ? null : <View style={s.none}><Empty title={w.allSized}>{w.allSizedWhy}</Empty></View>}
      {list(w.waitsForPoints, waits)}{list(w.sizedByAgents, dealt)}
    </View>
  );
}
