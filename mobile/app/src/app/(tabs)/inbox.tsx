// Inbox (docs/adr/0065, 0089): what waits for the person, what they have asked, and what is over, apart from the chat. Agenity
// says what stands here, in which order and how many; the app shows it. An Agenity from before shows what it has.
import { useRouter } from 'expo-router';
import { useEffect, useState } from 'react';
import { View } from 'react-native';
import { listAt } from '../../../../../web/src/lib/inbox.js';
import frame from '../../../../../web/src/words/frame.js';
import t from '../../../../../web/src/words/inbox.js';
import { take, useAsked, type Kind } from '../../filter';
import type { List, Row } from '../../inbox';
import { HowItGoes } from '../../parts/HowItGoes';
import { Button } from '../../parts/Button';
import { Empty } from '../../parts/Empty';
import { InRow, type Show } from '../../parts/InRow';
import { Offer } from '../../parts/Offer';
import { OldInbox } from '../../parts/OldInbox';
import { Place } from '../../parts/Place';
import { Tabs } from '../../parts/Tabs';
import { Text } from '../../parts/Text';
import { Trouble } from '../../parts/Trouble';
import { Waiting } from '../../parts/Waiting';
import { useProject } from '../../project';
import { useReads, wordsOf } from '../../reads';
import { ask, useApp } from '../../store';
import { SIZE, SPACE, styles } from '../../theme';
import { w } from '../../words';
import home from '../../words/home.js';

const SHOWS: Show[] = ['open', 'asked', 'done'], GROUPS = ['waits', 'time', 'read', 'later'] as const;
const useStyles = styles((c) => ({
  in: { margin: SIZE.side, marginTop: SPACE[3], gap: SPACE[3] }, head: { flexDirection: 'row', alignItems: 'baseline', gap: 6, paddingHorizontal: SIZE.side, paddingTop: SPACE[3], paddingBottom: SPACE[1] }, line: { borderTopWidth: 1, borderTopColor: c.line }, more: { margin: SIZE.side },
}));

export default function Inbox() {
  const s = useStyles(), router = useRouter(), { project, names } = useProject(), forYou = useApp((a) => a.forYou), [show, setShow] = useState<Show>('open'), [how, setHow] = useState(false);
  const kind = useAsked('inbox').kind ?? '', path = listAt({ show, project, kind: show === 'asked' ? '' : kind });
  const { is, trouble, status, again } = useReads<List>(path), old = !is && status === 404, all = !project && names.length > 1;
  const [older, setOlder] = useState<{ of: string; rows: Row[]; more: boolean; busy?: boolean; wrong?: string }>({ of: '', rows: [], more: false }), pages = older.of === path ? older : null;
  useEffect(() => setOlder({ of: '', rows: [], more: false }), [path]);
  const counts = is?.counts, kinds: Kind[] = old || show === 'asked' || how ? [] : [{ id: 'kind', label: t.kind, every: t.every, options: Object.entries(t.kinds).map(([id, label]) => ({ id, label, count: show === 'open' ? counts?.kinds[id] : undefined })) }];
  const items = [...(is?.items ?? []), ...(pages?.rows ?? []).filter((row) => !is?.items.some((i) => i.id === row.id))], last = items.at(-1);
  async function further() {
    if (!last) return;
    setOlder((was) => ({ ...was, of: path, busy: true, wrong: '' }));
    try { const got = await ask<List>('GET', listAt({ show, project, kind: show === 'asked' ? '' : kind, before: (show === 'done' && last.ended) || last.at })); setOlder({ of: path, rows: [...(pages?.rows ?? []), ...got.items], more: !!got.more }); }
    catch (e) { setOlder((was) => ({ ...was, busy: false, wrong: wordsOf(e) })); }
  }
  const row = (i: Row) => <InRow key={i.id} i={i} show={show} all={all} onPress={() => router.push({ pathname: '/inbox/[id]', params: { id: i.id } })} />;
  const elsewhere = project ? Math.max(0, forYou - (counts?.open ?? 0)) : 0;
  const none = kind && show !== 'asked' ? <Empty title={t.noneOf} action={<Button onPress={() => router.push({ pathname: '/filter', params: { kind: 'kind' } })}>{t.showAll}</Button>}>{t.noneOfWhy}</Empty>
    : show === 'open' && project && elsewhere ? <Empty title={t.noneIn(home.called(project))} action={<Button onPress={() => take('')}>{t.everywhere}</Button>}>{t.elsewhere(elsewhere)}</Empty>
    : <Empty title={t.none[show]}>{t.noneWhy[show]}</Empty>;
  return (
    <Place title={t.title} place="inbox" kinds={kinds} past={w.places.inboxNow}
      action={old ? null : <Button sign={how ? undefined : 'question'} onPress={() => setHow(!how)}>{how ? t.how.close : t.how.ask}</Button>}
      tabs={old || how ? null : <Tabs<Show> label={t.title} options={SHOWS.map((id) => ({ id, label: t.tabs[id], count: id === 'done' ? undefined : counts?.[id] }))} value={show} onchange={setShow} />}>
      {how ? <HowItGoes /> : old ? <OldInbox /> : !is ? <View style={s.in}>{trouble ? <Trouble title={t.trouble} why={trouble} onagain={again} /> : <Waiting what={t.what} rows={4} />}</View> : (
        <>
          {show === 'open' ? <Offer /> : null}
          {!items.length ? <View style={s.in}>{none}</View>
            : show === 'open' && is.groups ? GROUPS.map((g) => { const of = items.filter((i) => i.group === g); return of.length ? <View key={g} role="list" aria-label={t.groups[g]}><View style={[s.head, g !== items[0].group && s.line]}><Text of="small" role="heading">{t.groups[g]}</Text><Text of="small" soft>{is.groups![g] ?? of.length}</Text></View>{of.map(row)}</View> : null; })
            : <View role="list" aria-label={t.tabs[show]}>{items.map(row)}</View>}
          {pages?.wrong ? <View style={s.in}><Trouble title={t.trouble} why={pages.wrong} onagain={further} /></View> : (pages ? pages.more || pages.busy : is.more) ? <View style={s.more}><Button busy={pages?.busy} onPress={further}>{t.older}</Button></View> : null}
        </>
      )}
    </Place>
  );
}
