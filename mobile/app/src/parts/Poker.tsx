// Poker: how big a ticket is and who said so, in its sheet: the cards of the agents, each with its reason. As the page's
// (web/src/components/board/Poker.svelte). One says a size on the page: a phone changes nothing on the board (docs/adr/0038).
import { useState } from 'react';
import { View } from 'react-native';
import { finalCards } from '../../../../web/src/lib/backlog.js';
import w from '../../../../web/src/words/board.js';
import type { Cards, Told, Vote } from '../sheet';
import { ROUND, SPACE, styles } from '../theme';
import { Button } from './Button';
import { Group } from './Group';
import { Text } from './Text';

const useStyles = styles((c) => ({
  all: { gap: SPACE[2] }, one: { flexDirection: 'row', gap: SPACE[3], alignItems: 'flex-start' }, card: { minWidth: 44, minHeight: 56, paddingHorizontal: SPACE[2], alignItems: 'center', justifyContent: 'center', borderRadius: ROUND['round-s'], borderWidth: 1, borderColor: c.edge, backgroundColor: c.ground }, words: { flex: 1, minWidth: 0 },
}));
export function Poker({ sheet, model }: { sheet: Told; model(id?: string): string }) {
  const s = useStyles(), { card, poker, yours, several } = sheet;
  if (!card || !('points' in card) || (card.column === 'proven' && !poker && !yours)) return null;
  return (
    <Group within title={w.size(card, poker, yours, several)}>
      <View style={s.all} testID="poker">
        {yours ? <Text>{w.yourSize(card, poker, several)}</Text> : null}
        {poker ? <>{!yours && !card.guessed && poker.points !== card.points ? <Text>{w.sizedSince(poker)}</Text> : null}<Said poker={poker} model={model} /></> : yours ? null : <Text of="small" soft>{card.guessed ? w.noVote(card, sheet.voices ?? 0) : w.notVoted}</Text>}
      </View>
    </Group>
  );
}

function Said({ poker, model }: { poker: Cards; model(id?: string): string }) {
  const last = finalCards(poker) as Vote[], first = poker.cards.filter((c) => !last.includes(c)), [all, show] = useState(false);
  return (
    <>
      <Text of="small" soft>{w.voted(poker, first, last)}</Text>
      {last.map((c, i) => <One key={i} c={c} model={model} />)}
      {poker.missing?.length ? <><Text of="strong">{w.lacks}</Text>{poker.missing.map((one) => <Text key={one}>{one}</Text>)}</> : null}
      {poker.like ? <Text of="small" soft>{w.like(poker.like)}</Text> : null}
      {first.length ? <><Button aria-expanded={all} onPress={() => show(!all)}>{w.firstCards}</Button>{all ? first.map((c, i) => <One key={i} c={c} model={model} />) : null}</> : null}
    </>
  );
}
function One({ c, model }: { c: Vote; model(id?: string): string }) {
  const s = useStyles();
  return <View style={s.one}><View style={s.card} aria-label={`${w.aCard} ${c.card}`} role="img"><Text of="name">{c.card}</Text></View><View style={s.words}><Text of="small" soft>{[model(c.model), c.question && w.looked(c.question)].filter(Boolean).join(' · ')}</Text><Text>{c.because || w.noReason}</Text></View></View>;
}
