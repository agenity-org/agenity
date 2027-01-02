// State: how far the project is, at every moment since its first ticket, and the answers to what a person asks of it (docs/adr/0037).
// It is the head of Home, one tap below it (docs/adr/0038), and has an address of its own. Home opens a part of it: what does not
// stand there already (docs/adr/0089).
import { useLocalSearchParams } from 'expo-router';
import frame from '../../../../web/src/words/frame.js';
import home from '../../../../web/src/words/home.js';
import { Hero } from '../parts/Hero';
import { Place } from '../parts/Place';
import { OldState } from '../parts/OldState';
import { Questions, type Part } from '../parts/Questions';
import { useProject } from '../project';
import { useCourse } from '../course';

export default function State() {
  const { team } = useProject(), known = useCourse(team), { part } = useLocalSearchParams<{ part?: Part }>();
  return <Place title={part === 'progress' ? home.numbers.all : part === 'cost' ? home.numbers.allCost : frame.state} place="state" back one>{team ? known?.old ? <OldState team={team} /> : <>{part ? null : <Hero key={team} team={team} />}<Questions key={`${team} asks`} team={team} part={part} /></> : null}</Place>;
}
