// Approval: what asks the person for a yes (docs/adr/0065), as the Inbox of the page shows it (web/src/components/inbox/Item.svelte):
// why, what it means, and the answers. A yes counts once, for exactly what stands here (shown), so the phone reads it anew before each.
// A step with a key shows what it runs too (docs/adr/0059, 5). "Yes from now on" is said on the page.
//
//   id      of GET /api/v1/home, approvals
//   who     who asks, for the person
//   when    when that was
//   onsaid  Agenity has the answer
import { useCallback, useEffect, useState } from 'react';
import { View } from 'react-native';
import t from '../../../../web/src/words/inbox.js';
import home from '../words/home.js';
import parts from '../../../../web/src/words/parts.js';
import steps from '../../../../web/src/words/steps.js';
import { loadHome } from '../home';
import { ask, loadChats } from '../store';
import { MONO, On, SPACE, styles } from '../theme';
import { Button } from './Button';
import { Card } from './Card';
import { SayBox } from './SayBox';
import { B, Text } from './Text';
import { Words } from './Words';

type Is = { title: string; text: string; why?: string; facts?: { name: string; text: string; warns?: boolean }[]; choices?: string[]; shown: string; acts?: boolean; said?: string; run?: string };
type Step = { step: { program?: { text: string } }; same: boolean };

const words = (e: unknown) => (e instanceof Error ? e.message : String(e)).replace(/^Error: /, '');
const useStyles = styles((c) => ({
  all: { gap: SPACE[2] }, answers: { flexDirection: 'row', flexWrap: 'wrap', gap: SPACE[2], marginTop: SPACE[2] },
  red: { color: c.red }, program: { fontFamily: MONO, fontSize: 13, lineHeight: 18, padding: SPACE[3], borderWidth: 1, borderColor: c.ink },
}));

export function Approval({ id, who, when, onsaid }: { id: string; who: string; when: string; onsaid(): void }) {
  const s = useStyles('ink'), at = `/inbox/${encodeURIComponent(id)}`;
  const [is, setIs] = useState<Is | null>(null), [runs, setRuns] = useState<Step | null>(null), [wrong, setWrong] = useState(''), [busy, setBusy] = useState(''), [opens, setOpens] = useState(''), [why, setWhy] = useState(''), [said, setSaid] = useState('');
  const read = useCallback(async () => {
    try {
      const got = await ask<Is>('GET', at);
      if (got.run) setRuns(await ask<Step>('GET', `/steps/runs/${encodeURIComponent(got.run)}`));
      setIs(got);
    } catch (e) { setWrong(words(e)); }
  }, [at]);
  useEffect(() => { read(); }, [read]);
  async function says(choice: string, text = '') {
    if (busy || !is) return;
    setBusy(choice); setWrong('');
    try {
      await ask('POST', `${at}/answer`, { choices: [choice], ...(text ? { text } : {}), shown: is.shown });
      setSaid(text ? `${choice}: ${text}` : choice); onsaid();
      loadChats(); loadHome();
    } catch (e) { setWrong(words(e)); read(); } // what stands there now can be another thing
    setBusy('');
  }
  if (!is) return <Card ask testID="approval">{wrong ? <View style={s.all}><Text of="strong" role="alert" style={s.red}>{wrong}</Text><View style={s.answers}><Button onPress={() => { setWrong(''); read(); }}>{parts.tryAgain}</Button></View></View> : <Text soft>{steps.loading}</Text>}</Card>;
  const [yes, no, ...more] = is.choices ?? [], stale = !!runs && !runs.same;
  return (
    <Card ask testID="approval">
      <View style={s.all}>
        <Text of="small" soft>{home.of(who, when)}</Text>
        <Text of="title" role="heading">{is.title}</Text>
        {is.text && is.text !== is.title ? <Words text={is.text} /> : null}
        {is.why ? <Text><B>{t.why4}</B> {is.why}</Text> : null}
        {(is.facts ?? []).map((f, i) => <View key={i} testID={f.warns ? 'warns' : 'fact'}><Text of="small" soft>{f.name}</Text><Text of={f.warns ? 'strong' : undefined} style={f.warns ? s.red : undefined}>{f.text}</Text></View>)}
        {runs ? <View style={s.answers}><Button aria-expanded={opens === 'program'} onPress={() => setOpens(opens === 'program' ? '' : 'program')}>{steps.program}</Button></View> : null}
        {opens === 'program' ? <Text style={s.program} testID="program">{runs?.step.program?.text || steps.noProgram}</Text> : null}
        {said ? <Text of="strong" role="status">{t.youSaid(said)}</Text> : !is.acts ? <Text of="strong" role="status">{t.over['']}</Text> : stale ? <Text of="strong" role="status" style={s.red}>{steps.changed}</Text> : (
          <>
            <View style={s.answers}>
              {yes ? <Button full sun busy={busy === yes} onPress={() => says(yes)}>{yes}</Button> : null}
              {[no, ...more].filter(Boolean).map((c) => <Button key={c} busy={busy === c} onPress={() => says(c)}>{c}</Button>)}
              {no ? <Button aria-expanded={opens === 'no'} onPress={() => setOpens(opens === 'no' ? '' : 'no')}>{steps.no}</Button> : null}
            </View>
            {opens === 'no' ? <On surface="ground"><SayBox value={why} onwrite={setWhy} label={steps.whyNot} placeholder={steps.whyNot} onsend={(text) => says(no, text.trim())} /></On> : null}
            <Text of="small" soft>{t.counts}</Text>
          </>
        )}
        {wrong ? <Text of="strong" role="alert" style={s.red}>{wrong}</Text> : null}
      </View>
    </Card>
  );
}
