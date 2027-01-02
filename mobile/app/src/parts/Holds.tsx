// Holds: in which projects a sentence of the person holds. One line says it, and a tap opens the choices. All projects stand
// there, because what is the person's own is about none of them. As the page's (web/src/components/library/Where.svelte).
//
//   value      the name of a project, '' for all of them
//   name       what its project was called, when it is not here any more
//   busy
//   onchange   (value)
import { useState } from 'react';
import { ActivityIndicator, View } from 'react-native';
import t from '../../../../web/src/words/mine.js';
import { useLook } from '../theme';
import { Icon } from './Icon';
import { Row, Rows } from './Row';
import { useProject } from '../project';

export function Holds({ value, name = '', busy, onchange }: { value: string; name?: string; busy?: boolean; onchange(value: string): void }) {
  const c = useLook(), { names } = useProject(), [open, setOpen] = useState(false), all = ['', ...names, ...(name && !names.includes(name) ? [name] : [])];
  const says = (p: string) => (p ? t.only(p) : t.everywhere);
  return (
    <View>
      <Row title={t.holds} more={says(value)} role="button" aria-expanded={open} disabled={busy} onPress={() => setOpen(!open)} tail={busy ? <ActivityIndicator size="small" color={c.ink} /> : <Icon name="down" size={20} color={c.ink} />} />
      {open ? <View role="radiogroup" aria-label={t.holds}><Rows>{all.map((p) => <Row key={p} title={says(p)} role="radio" aria-checked={p === value} onPress={() => { setOpen(false); if (p !== value) onchange(p); }} tail={p === value ? <Icon name="check" size={22} color={c.ink} /> : undefined} />)}</Rows></View> : null}
    </View>
  );
}
