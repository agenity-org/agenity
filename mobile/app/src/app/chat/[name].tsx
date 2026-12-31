import { useLocalSearchParams } from 'expo-router';
import { Conversation } from '../../parts/Conversation';

export default function Chat() { return <Conversation name={useLocalSearchParams<{ name: string }>().name} />; }
