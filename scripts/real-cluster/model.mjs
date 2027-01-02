// A stand-in for a model behind an OpenAI-compatible interface, for scripts/real-cluster.sh: it costs
// nothing and does the same each time. What it does stands in the message to the agent:
//
//   word: <word>        its answer begins with this
//   run: <command>      it runs this, and answers with the lines that begin with "says "
//   try: <command>      the same in a box of Agenity, with the tool for that
//   smaller: <command>  it runs this instead when Agenity says that the container has ended
//   knows: <words>      it answers with what came after these words when a command printed them, however long ago.
//                       It has that from its conversation only: Agenity repeats orders and answers, no more
//
// It gets the message as every model does. An agent that is spoken with has it whole, behind a line
// [agenity-message <ID> from=<name>]. For one that works in its terminal a line says that a message
// is there, and the tool get_task reads it. The key and the port come from the environment.
import { createServer } from 'node:http';

const { KEY, PORT } = process.env;
let n = 0;

/** All text in v, also in JSON inside of a text. */
function text(v) {
  if (typeof v === 'string') {
    try {
      const inside = JSON.parse(v);
      return inside && typeof inside === 'object' ? text(inside) : v;
    } catch {
      return v;
    }
  }
  return v && typeof v === 'object' ? Object.values(v).map(text).join('\n') : '';
}

/** What a message wants. The last order that Agenity repeats has "> " in front of each line. */
function order(message) {
  const line = (key) => message.match(new RegExp(`^(?:> )?${key}: (.*)$`, 'm'))?.[1];
  const why = message.includes('Your container ended') ? message.match(/The reason: “([^”]*)”/)?.[1] ?? 'nobody says it' : '';
  return { word: line('word'), why, run: why ? line('smaller') : line('run'), tries: why ? undefined : line('try'), knows: line('knows'), repeated: /^> word: /m.test(message) };
}

const WAITS = 'sleep 2';
/** What the model says next, from the whole conversation. */
function next(r) {
  const names = (r.tools ?? []).map((t) => t.function.name);
  const tool = (end) => names.find((t) => t === end || t.endsWith(`_${end}`));
  if (!tool('get_task')) {
    if (!names.length || /\btitle\b/i.test(text(r.messages[0]?.content).slice(0, 400))) return { text: 'A conversation' }; // it is asked for a title
    // The first request of a turn can come before the program has Agenity's tools. It waits a moment, and with the next request they are there.
    return { call: [tool('bash') ?? tool('shell'), { command: WAITS, description: 'waits for its tools' }] };
  }
  const there = new Set(), read = new Set(), calls = new Map(), done = new Set();
  let orders = [], heard = ''; // since its last answer, and all that was ever printed for it
  // Agenity repeats the last order after a break. One that it still has and had not begun is that same one, and is done once.
  const gets = (o) => { orders = [...orders.filter((e) => !o.repeated || e.word !== o.word || e.printed !== undefined), o]; };
  const open = () => orders.find((o) => (o.run || o.tries) && o.printed === undefined);
  for (const m of r.messages) {
    if (m.role === 'user') {
      const said = text(m.content);
      for (const [, id] of said.matchAll(/agenity-knock taskID=([\w-]{8,})/g)) there.add(id);
      // One that came twice is done twice, and the answers say so. With the note that it can have come before it is done once.
      const parts = said.split(/^(?=\[agenity-message )/m);
      for (const [i, whole] of parts.entries()) {
        const id = whole.match(/^\[agenity-message ([\w-]{8,}) from=/)?.[1];
        const noted = parts[i - 1]?.includes('You may have had this message before');
        if (id && !(noted && (done.has(id) || orders.some((o) => o.id === id)))) gets({ ...order(whole), id });
      }
    }
    if (m.role === 'assistant') {
      if (!m.tool_calls?.length) {
        for (const o of orders) if (o.id && o.printed !== undefined) done.add(o.id);
        orders = [];
      }
      for (const c of m.tool_calls ?? []) calls.set(c.id, c.function);
    }
    if (m.role === 'tool') {
      const call = calls.get(m.tool_call_id);
      if (call?.arguments?.includes(`"${WAITS}"`)) continue; // no order of anybody
      if (call?.name === tool('get_task')) {
        read.add(JSON.parse(call.arguments).taskID);
        gets(order(text(m.content)));
      } else {
        heard += `${text(m.content)}\n`;
        if (open()) open().printed = text(m.content);
      }
    }
  }
  const now = open();
  if (now?.run) return { call: [tool('bash') ?? tool('shell'), { command: now.run, description: 'does what the message says' }] };
  if (now) return { call: [tool('try'), { command: now.tries, wait: 50 }] };
  const unread = [...there].find((id) => !read.has(id));
  if (unread) return { call: [tool('get_task'), { taskID: unread }] };
  for (const o of orders) if (o.knows) o.printed = `says ${heard.split('\n').findLast((l) => l.startsWith(`${o.knows} `))?.slice(o.knows.length + 1) ?? 'nothing of that'}`;
  const says = (o) => (o.printed.match(/^says .*$/gm) ?? ['it printed nothing for me']).map((l) => l.replace(/^says /, '')).join(', ');
  // A step that was cut off, and that it was told to do again, has no answer of its own.
  const again = (o, i) => !/^says /m.test(o.printed) && orders.slice(i + 1).some((later) => later.word === o.word);
  return { text: orders.filter((o, i) => o.printed !== undefined && !again(o, i)).map((o) => `${o.word}: ${o.why && `I read why: ${o.why} `}${says(o)}`).join('\n') || 'There is nothing to do.' };
}

createServer((q, a) => {
  const json = (status, v) => { a.writeHead(status, { 'content-type': 'application/json' }); a.end(JSON.stringify(v)); };
  if (q.headers.authorization !== `Bearer ${KEY}`) return json(401, { error: { message: 'wrong key' } });
  if (q.method === 'GET') return json(200, { object: 'list', data: [{ id: 'stand-in' }] });
  let body = '';
  q.setEncoding('utf8').on('data', (d) => { body += d; }).on('end', () => {
    const r = JSON.parse(body), does = next(r), id = `answer-${++n}`;
    if (does.call && does.call[0] === undefined) console.log(`has no such tool, only ${r.tools.map((t) => t.function.name).join(' ')}`);
    console.log(JSON.stringify({ n, messages: r.messages.length, does }));
    const calls = does.call && [{ index: 0, id: `call-${n}`, type: 'function', function: { name: does.call[0], arguments: JSON.stringify(does.call[1]) } }];
    const reason = calls ? 'tool_calls' : 'stop';
    const message = { role: 'assistant', content: does.text ?? '', ...(calls && { tool_calls: calls }) };
    const asked = Math.ceil(body.length / 4), usage = { prompt_tokens: asked, completion_tokens: 20, total_tokens: asked + 20 };
    if (!r.stream) return json(200, { id, object: 'chat.completion', created: 1, model: r.model, choices: [{ index: 0, message, finish_reason: reason }], usage });
    a.writeHead(200, { 'content-type': 'text/event-stream' });
    const send = (v) => a.write(`data: ${JSON.stringify({ id, object: 'chat.completion.chunk', created: 1, model: r.model, ...v })}\n\n`);
    send({ choices: [{ index: 0, delta: message, finish_reason: null }] });
    send({ choices: [{ index: 0, delta: {}, finish_reason: reason }] });
    if (r.stream_options?.include_usage) send({ choices: [], usage });
    return a.end('data: [DONE]\n\n');
  });
}).listen(+PORT, function listens() { console.log(`listens on ${this.address().port}`); });
