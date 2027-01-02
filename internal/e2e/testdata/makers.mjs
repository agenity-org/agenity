// The makers of Codex and of Claude Code, made up, at their own names: for point 17 of scripts/real-cluster.sh, and for
// TestTheRealProgramsReachTheirMakersThroughAgenity, which shows without a cluster that the real programs take it for them.
// A sign-in with a code is done at once. To "look around" a model runs one command first, and when it sees what that says
// it answers. Both work in their terminal: they get a line that a message is there, and read that with the tool of Agenity first. The certificate lies in the folder that this is started with. Its log has each host and path, "asked" and "heard".
import { readFileSync } from 'node:fs';
import { createServer } from 'node:https';
import { zstdDecompressSync } from 'node:zlib';

const { PORT = 443 } = process.env, folder = process.argv[2];
const command = 'env > "$HOME/env-of-a-command"; echo did-$((10+7))', did = 'did-17';

const part = (what) => Buffer.from(JSON.stringify(what)).toString('base64url');
const token = [{ alg: 'none', typ: 'JWT' }, {
  email: 'ann@example.org', exp: Math.round(Date.now() / 1000) + 864000,
  'https://api.openai.com/auth': { chatgpt_plan_type: 'plus', chatgpt_user_id: 'user-1', chatgpt_account_id: 'acc-1' },
}].map(part).join('.') + '.made-up';
const signIn = {
  '/deviceauth/usercode': { device_auth_id: 'made-up', user_code: 'MADE-4242', interval: '1' },
  '/deviceauth/token': { authorization_code: 'made-up', code_challenge: 'made-up', code_verifier: 'made-up' },
  '/oauth/token': { id_token: token, access_token: token, refresh_token: 'made-up' },
  '/accounts/check': {
    accounts: [{ id: 'acc-1', can_access_with_session: true, plan_type: 'plus', workspace_backend_origin: 'NO_CONSTRAINT', account_routing_override: 'NO_CONSTRAINT', name: 'Ann', structure: 'personal' }],
    account_ordering: ['acc-1'], default_account_id: 'acc-1',
  },
};

// What a model of the one and of the other says. runs: it wants to run the command first. reads: before that, the message.
const codex = (id, runs, answer, body, reads) => {
  let item = { type: 'message', role: 'assistant', content: [{ type: 'output_text', text: answer }] };
  const args = JSON.stringify({ cmd: command });
  if (reads) item = { type: 'custom_tool_call', name: 'exec', input: `text(await tools.${reads.tool}(${JSON.stringify(reads.args)}))` };
  else if (runs && body.includes('"name":"exec_command"')) item = { type: 'function_call', name: 'exec_command', arguments: args };
  else if (runs) item = { type: 'custom_tool_call', name: 'exec', input: `text(await tools.exec_command(${args}))` };
  return [
    { type: 'response.created', response: { id } },
    { type: 'response.output_item.done', item: { ...item, id: `i${id}`, call_id: `c${id}` } },
    { type: 'response.completed', response: { id, usage: { input_tokens: 10, output_tokens: 5, total_tokens: 15 } } },
  ];
};
const claude = (id, runs, answer, reads) => [
  { type: 'message_start', message: { id, type: 'message', role: 'assistant', model: 'made-up', content: [], stop_reason: null, usage: { input_tokens: 10, output_tokens: 1 } } },
  { type: 'content_block_start', index: 0, content_block: runs || reads ? { type: 'tool_use', id: `t${id}`, name: reads ? reads.tool : 'Bash', input: {} } : { type: 'text', text: '' } },
  { type: 'content_block_delta', index: 0, delta: runs || reads ? { type: 'input_json_delta', partial_json: JSON.stringify(reads ? reads.args : { command, description: 'Look' }) } : { type: 'text_delta', text: answer } },
  { type: 'content_block_stop', index: 0 },
  { type: 'message_delta', delta: { stop_reason: runs || reads ? 'tool_use' : 'end_turn' }, usage: { output_tokens: 5 } },
  { type: 'message_stop' },
];

/** The call that reads the message of which a line speaks, once. */
const unread = (body) => {
  const id = body.match(/\[agenity-knock taskID=([\w-]+) from=/)?.[1], tool = body.match(/mcp__\w*get_task\b/)?.[0];
  const has = [`${tool}({`, `"taskID":"${id}"`].some((call) => body.includes(call));
  return id && tool && !has && { tool, args: { taskID: id } };
};

let n = 0;
const server = createServer({ cert: readFileSync(`${folder}/site.crt`), key: readFileSync(`${folder}/site.key`) }, async (req, res) => {
  const parts = [], { host } = req.headers, at = req.url.split('?')[0];
  for await (const one of req) parts.push(one);
  let body = Buffer.concat(parts);
  if (req.headers['content-encoding'] === 'zstd') body = zstdDecompressSync(body);
  body = body.toString();
  console.log(host + at);
  const asked = body.includes('look around'), heard = body.includes(did);
  if (asked) console.log(`asked ${host}`);
  if (heard) console.log(`heard ${host}`);

  const json = (code, what) => res.writeHead(code, { 'Content-Type': 'application/json' }).end(JSON.stringify(what));
  const says = (all) => res.writeHead(200, { 'Content-Type': 'text/event-stream' }).end(all.map((e) => `event: ${e.type}\ndata: ${JSON.stringify(e)}\n\n`).join(''));
  const known = Object.keys(signIn).find((end) => at.endsWith(end));
  if (known) return json(200, signIn[known]);
  if (req.headers.upgrade) return res.writeHead(426).end(); // then Codex asks without a WebSocket
  n += 1;
  const answer = heard ? 'look: heard-42' : 'Yes.';
  // For the title of a conversation they ask without tools.
  const title = body.includes('single-line task title');
  if (at.endsWith('/responses')) return says(codex(`r${n}`, asked && !heard && !title, answer, body, !asked && !title && unread(body)));
  if (at === '/v1/messages') return says(claude(`m${n}`, asked && !heard && body.includes('"name":"Bash"'), answer, !asked && body.includes('"name":"Bash"') && unread(body)));
  return json(404, { detail: 'not here' });
});
server.listen(PORT, () => console.log(`at ${server.address().port}`));
