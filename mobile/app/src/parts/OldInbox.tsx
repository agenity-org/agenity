// OldInbox: what waits for the person at an Agenity that has no Inbox yet: the questions, the approvals and what there is to look
// at, as its Home says them (docs/adr/0031). One that has no Home either says it in the chats.
import { useEffect, useState } from 'react';
import { View } from 'react-native';
import page from '../../../../web/src/words/inbox.js';
import { useFocused } from '../focus';
import { loadHome, useHome, useHomeWatched, type Item, type Waits } from '../home';
import { whenWas } from '../said';
import { SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import t from '../words/home.js';
import { Approval } from './Approval';
import { Empty } from './Empty';
import { Look } from './Look';
import { Question } from './Question';
import { Text } from './Text';
import { Trouble } from './Trouble';
import { Waiting } from './Waiting';

const useStyles = styles(() => ({ all: { margin: SIZE.side, marginTop: SPACE[3], gap: SPACE[3] } }));
const inTime = (a: { at: string }, b: { at: string }) => (a.at < b.at ? -1 : 1);
export function OldInbox() {
  const s = useStyles(), { home, trouble, old } = useHome(), here = useFocused();
  useHomeWatched(false);
  // What they have just answered or kept stays here until they go, so that they can read what became of it.
  const [gave, setGave] = useState<Waits[]>([]), [kept, setKept] = useState<Item[]>([]);
  useEffect(() => { if (!here) { setGave([]); setKept([]); } }, [here]);
  if (!home) return <View style={s.all}>{old ? <Empty title={page.none.open}>{w.places.old}</Empty> : trouble ? <Trouble title={t.notShown} why={trouble} onagain={loadHome} /> : <Waiting what={t.the} rows={4} />}</View>;
  const leads = new Set([home.lead, ...home.projects.map((p) => p.lead)].filter(Boolean)), mine = (team: string) => home.all || team === home.name;
  const whoIs = (name: string, team: string) => { const is = t.agent(name, leads.has(name)); return home.all && team ? t.of(is, team) : is; }, when = (at: string) => whenWas(at);
  const asks = [...(home.approvals ?? []), ...gave.filter((g) => mine(g.team) && !home.approvals?.some((a) => a.id === g.id))].sort(inTime), look = [...home.look, ...kept.filter((k) => mine(k.team) && !home.look.some((l) => l.id === k.id))].sort(inTime);
  if (!asks.length && !home.questions.length && !look.length) return <View style={s.all}><Empty title={t.quiet(home) || page.none.open} /></View>;
  return (
    <View style={s.all}>
      {asks.map((a) => <Approval key={a.id} id={a.id} who={whoIs(a.from, a.team)} when={when(a.at)} onsaid={() => setGave((was) => [...was, a])} />)}
      {home.questions.map((q) => <Question key={q.id} q={q} who={whoIs(q.from, q.team)} when={when(q.at)} />)}
      {look.length ? <Text of="title" role="heading">{t.look}</Text> : null}
      {look.map((l) => <Look key={l.id} l={l} who={whoIs(l.from, l.team)} when={when(l.at)} onkept={(k) => setKept((was) => [...was, k])} />)}
    </View>
  );
}
