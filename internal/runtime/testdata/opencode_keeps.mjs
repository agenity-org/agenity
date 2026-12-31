// Runs the plugin where Agenity speaks with OpenCode over ACP, and prints what it hands over. Its argument is the
// plugin, and on the input comes the case: what Agenity answers to each hand-over, "away" for nobody, and what
// OpenCode does, one after the other: "step", "idle", "helper" (a step of a session of a helper), "says" (there is one
// message more) and "waits".
import { readFileSync } from "node:fs"
import { pathToFileURL } from "node:url"
import { gunzipSync } from "node:zlib"

const { answers, does } = JSON.parse(readFileSync(0, "utf8"))
const later = globalThis.setTimeout
globalThis.setTimeout = (call, ms) => later(call, ms / 100) // it tries again every 5 seconds
const got = []
const messages = [{ id: "m0" }]
globalThis.fetch = async (url, { method, headers, body }) => {
  const answer = answers.length > 1 ? answers.shift() : answers[0]
  const { info, messages } = JSON.parse(gunzipSync(body))
  got.push({ url, method, sign: headers.Authorization, id: info.id, messages: messages.length, answer: String(answer) })
  if (answer === "away") throw new TypeError("fetch failed")
  return { status: answer, statusText: "x", arrayBuffer: async () => new ArrayBuffer() }
}
const hooks = {}
const plugin = (await import(pathToFileURL(process.argv[2]))).default
await plugin.setup({
  options: { url: "http://agenity/mcp", talk: "http://agenity/talk", agent: "ada" },
  session: {
    hook: async (name, callback) => {
      hooks[name] = callback
    },
    get: async ({ sessionID }) => ({ id: sessionID, ...(sessionID === "ses_helper" ? { parentID: "ses_ada" } : {}) }),
    context: async () => [...messages],
  },
})
for (const what of does) {
  if (what === "step") await hooks["experimental.step"]({ sessionID: "ses_ada" })
  if (what === "idle") await hooks["experimental.idle"]({ sessionID: "ses_ada", background: [] })
  if (what === "helper") await hooks["experimental.step"]({ sessionID: "ses_helper" })
  if (what === "says") messages.push({ id: "m" + messages.length })
  if (what === "waits") await new Promise((done) => later(done, 300))
}
console.log(JSON.stringify(got))
