// The conversation aloud in Talk. The browser of the tests does not turn speech into text and
// has no voice, so both are stand-ins here, in the form that browsers give them (Web Speech
// API). Its microphone hears a sound file.
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test, expect, type Page } from "@playwright/test";
import { agent, standIn, type StandIn } from "./stand-in";
import { paleTexts } from "./contrast";
import { agenity, dashboard, endAll, listening as listens, notBuilt, soon } from "./program";
import { sentences, wav } from "../src/lib/speech.js";

let api: StandIn;
let sent: string[];
let pageErrors: string[];

/** Seconds of something like speech: a deep voice that says four syllables in a second. */
const voice = (seconds: number, loud = 0.3, rate = 16000) => Float32Array.from({ length: seconds * rate }, (_, i) => {
  const t = i / rate, tone = [1, 2, 3, 4, 5, 6].reduce((n, h) => n + Math.sin(2 * Math.PI * 140 * h * t + 3 * Math.sin(5 * t)) / h, 0);
  return loud * tone * Math.max(0, Math.sin(2 * Math.PI * 2 * t)) ** 0.5;
});
const silence = (seconds: number) => new Float32Array(seconds * 16000);
const MICROPHONE = join(tmpdir(), `agenity-microphone-${process.pid}.wav`);
writeFileSync(MICROPHONE, Buffer.from(wav(Float32Array.from([...silence(1), ...voice(1.5), ...silence(60)]))));

test.use({ locale: "en-GB", launchOptions: { args: ["--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream", `--use-file-for-fake-audio-capture=${MICROPHONE}`] } });
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent("lead", { team: "shop", role: "orchestrator" })];
  api.messages = [from("lead", "An old message.")];
  sent = []; pageErrors = [];
  page.on("pageerror", (e) => pageErrors.push(e.message));
  await page.route("**/api/v1/teams/shop/messages", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    const { body } = route.request().postDataJSON();
    sent.push(body);
    api.messages.push({ ...from("operator", body), delivered: ["lead"] });
    return route.fulfill({ status: 201, json: {} });
  });
});
test.afterEach(async () => {
  await api.close();
  await endAll();
  expect(pageErrors, "errors on the page").toEqual([]);
});

let n = 0;
const from = (author: string, body: string, more: object = {}) => ({ id: `t${++n}`, author, body, created_at: new Date(Date.now() + n).toISOString(), ...more });

/** Opens Talk in a browser that can hear and speak, or only one of them. */
async function talk(page: Page, can: { hears?: boolean; speaks?: boolean } = {}) {
  await opens(page, can);
  await page.getByRole("tab", { name: "Talk" }).click();
  await expect(page.getByTestId("transcript-row")).toContainText("An old message.");
}
async function opens(page: Page, { hears = true, speaks = true } = {}) {
  await page.addInitScript(([hears, speaks]) => {
    localStorage.setItem("chepherd-token", "x");
    const w = window as any;
    w.ears = []; w.read = [];
    class Ear {
      on = false; onresult: any; onerror: any; onend: any; lang = "";
      constructor() { w.ears.push(this); }
      start() { this.on = true; }
      abort() { this.on = false; }
      hears(...parts: string[]) { this.onresult({ results: parts.map((transcript) => [{ transcript }]) }); }
    }
    Object.defineProperty(w, "SpeechRecognition", { value: undefined, configurable: true });
    Object.defineProperty(w, "webkitSpeechRecognition", { value: hears ? Ear : undefined, configurable: true });
    const voice = { now: null as any, speak(u: any) { if (u.text) { w.read.push(u.text); voice.now = u; u.onstart?.(); } }, cancel() { const u = voice.now; voice.now = null; u?.onend?.(); }, ends() { const u = voice.now; voice.now = null; u.onend(); } };
    Object.defineProperty(w, "speechSynthesis", { value: speaks ? voice : undefined, configurable: true });
  }, [hears, speaks]);
  await page.goto(api.url + "/app/");
}
const button = (page: Page) => page.getByTestId("talk-aloud");
const stop = (page: Page) => page.getByRole("button", { name: "Stop talking aloud" });
const state = (page: Page) => page.getByTestId("talk-aloud-state").getByRole("status");
const hears = (page: Page, ...parts: string[]) => page.evaluate((p) => (window as any).ears.at(-1).hears(...p), parts);
const listening = (page: Page) => page.evaluate(() => (window as any).ears.filter((e: any) => e.on).length);
const read = (page: Page) => page.evaluate(() => (window as any).read);
const ends = (page: Page) => page.evaluate(() => (window as any).speechSynthesis.ends());
const comes = (_: Page, ...all: object[]) => { api.messages.push(...all); api.news(); };

for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 700 }]) {
  test(`what a person says goes to the lead, and its answer is read out, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    await talk(page);
    await button(page).click();
    await expect(state(page)).toHaveText("Listening. A short pause sends what you said.");
    await hears(page, "Make a page");
    await expect(page.getByTestId("talk-aloud-state").locator("q")).toHaveText("Make a page");
    await hears(page, "Make a page", "for my shop");
    expect(sent, "nobody has paused yet").toEqual([]);
    await page.screenshot({ path: info.outputPath("aloud.png") });
    expect(await paleTexts(page, "[data-testid=\"talk-aloud-state\"]")).toEqual([]);
    await expect.poll(() => sent, "after a pause").toEqual(["Make a page for my shop"]);
    await expect(page.getByTestId("transcript-compose")).toHaveValue("");
    expect(await read(page), "neither the old message nor the own one").toEqual([]);

    await comes(page, { ...from("lead", "Write the page"), delivered: ["helper"] }, from("lead", "**What** is the name of the shop?\n\n- I suggest `Blue`."));
    await expect(state(page)).toHaveText("Reading what lead wrote.");
    expect(await read(page), "only what is for the person").toEqual(["What is the name of the shop?"]);
    expect(await listening(page), "it does not hear itself").toBe(0);
    await ends(page);
    await expect.poll(() => read(page)).toEqual(["What is the name of the shop?", "I suggest Blue."]);
    await ends(page);
    await expect(state(page)).toHaveText(/^Listening/);
    expect(await listening(page)).toBe(1);

    await stop(page).click();
    expect(await listening(page), "it listens only while the person wants it").toBe(0);
    await expect(page.getByTestId("talk-aloud-state")).toHaveCount(0);
  });
}

test("a person can stop the reading, and then speaks at once", async ({ page }) => {
  await talk(page);
  await button(page).click();
  await comes(page, from("lead", "One. Two. Three."), from("lead", "And four."));
  await expect(state(page)).toHaveText("Reading what lead wrote.");
  await page.getByRole("button", { name: "Stop reading" }).click();
  await expect(state(page)).toHaveText(/^Listening/);
  expect(await read(page)).toEqual(["One."]);
  await hears(page, "Go on");
  await expect.poll(() => sent).toEqual(["Go on"]);
});

test("what is typed in Talk stays there while a person speaks", async ({ page }) => {
  await talk(page);
  await page.getByTestId("transcript-compose").fill("@helper look at");
  await button(page).click();
  await hears(page, "good");
  await hears(page, "good morning");
  await expect.poll(() => sent).toEqual(["good morning"]);
  await expect(page.getByTestId("transcript-compose")).toHaveValue("@helper look at");
});

test("the conversation goes on while the person looks at another tab, and in another team", async ({ page }) => {
  api.sessions.push(agent("mia", { team: "blog" }));
  await talk(page);
  await button(page).click();
  await expect(button(page), "one way to stop it is enough").toHaveCount(0);
  await page.getByRole("tab", { name: "Changes" }).click();
  await expect(page.getByTestId("transcript-compose")).toHaveCount(0);
  await hears(page, "Make a page");
  await expect.poll(() => sent).toEqual(["Make a page"]);
  await comes(page, from("lead", "What is its name?"));
  await expect.poll(() => read(page)).toEqual(["What is its name?"]);
  await ends(page);
  await page.getByRole("tab", { name: "Talk" }).click();
  await expect(state(page)).toHaveText(/^Listening/);
  await page.getByTestId("team-picker").selectOption("blog");
  await expect(button(page), "it can go on with the other team").toHaveText("Talk aloud");
  await expect(page.getByTestId("talk-aloud-state")).toContainText("Aloud with shop");
  expect(await listening(page)).toBe(1);
  await button(page).click();
  await expect(page.getByTestId("talk-aloud-state")).toContainText("Aloud with blog");
  expect(await listening(page), "with one team at a time").toBe(1);
  await stop(page).click();
  expect(await listening(page)).toBe(0);
});

test("what did not arrive can be sent again", async ({ page }) => {
  await talk(page);
  await button(page).click();
  let full = true;
  await page.route("**/api/v1/teams/shop/messages", (route) => (full && route.request().method() === "POST" ? route.fulfill({ status: 500, json: { error: "The disk is full." } }) : route.fallback()));
  await hears(page, "Make a page");
  await expect(state(page)).toContainText("That was not sent. The disk is full.");
  await expect(page.getByTestId("talk-aloud-state").locator("q")).toHaveText("Make a page");
  expect(sent).toEqual([]);
  full = false;
  await page.getByRole("button", { name: "Send it again" }).click();
  await expect.poll(() => sent).toEqual(["Make a page"]);
  await expect(page.getByRole("button", { name: "Send it again" })).toHaveCount(0);
});

test("the browser ends after a silence, and the sentence goes on", async ({ page }) => {
  await talk(page);
  await button(page).click();
  await hears(page, "Make it");
  await page.evaluate(() => (window as any).ears.at(-1).onend());
  expect(await listening(page)).toBe(2); // the stand-in of the first one never says that it is off
  await hears(page, "blue");
  await expect.poll(() => sent).toEqual(["Make it blue"]);
});

test("a phone that says a result again, longer, sends the words once", async ({ page }) => {
  await talk(page);
  await button(page).click();
  await hears(page, "make", "make a", "Make a page", "for the shop");
  await expect.poll(() => sent).toEqual(["Make a page for the shop"]);
});

test("it does not listen for ever when nobody speaks, and again after an answer", async ({ page }) => {
  await page.clock.install();
  await talk(page);
  await button(page).click();
  await expect(state(page)).toHaveText(/^Listening/);
  await page.clock.runFor(61_000);
  await expect(state(page)).toHaveText("Not listening any more: nobody has spoken for a minute.");
  expect(await listening(page)).toBe(0);
  await comes(page, from("lead", "Done."));
  await expect.poll(() => read(page)).toEqual(["Done."]);
  await ends(page);
  await expect(state(page)).toHaveText(/^Listening/);
  await page.clock.runFor(61_000);
  await page.getByRole("button", { name: "Listen again" }).click();
  expect(await listening(page)).toBe(1);
});

test("without the right to the microphone the page says so, and still reads", async ({ page }) => {
  await talk(page);
  await button(page).click();
  await page.evaluate(() => (window as any).ears.at(-1).onerror({ error: "not-allowed" }));
  await expect(state(page)).toHaveText("The browser may not use the microphone. Allow it in the address bar, then try again.");
  await comes(page, from("lead", "Done."));
  await expect.poll(() => read(page)).toEqual(["Done."]);
  await ends(page);
  await expect(state(page)).toHaveText(/may not use the microphone/);
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(state(page)).toHaveText(/^Listening/);
});

test("a browser that cannot listen reads only, and one that can do neither offers nothing", async ({ page, browser }) => {
  await talk(page, { hears: false });
  await expect(button(page)).toHaveText("Read answers aloud");
  await button(page).click();
  await expect(state(page)).toContainText("It reads the answers to you.");
  const other = await browser.newPage();
  await talk(other, { hears: false, speaks: false });
  await expect(button(other)).toHaveCount(0);
  await other.close();
});


for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 700 }]) {
  test(`a person speaks to the lead from the first screen on, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    api.sessions = []; api.messages = [];
    api.vault = [{ id: "c1", label: "my account", provider: "claude-oauth" }];
    await opens(page);
    const start = page.getByTestId("ws-start"), field = start.getByRole("textbox");
    await field.fill("A website.");
    await start.getByRole("button", { name: "Speak instead of typing" }).click();
    await hears(page, "It is for");
    await expect(field).toHaveValue("A website. It is for");
    await page.screenshot({ path: info.outputPath("aloud.png") });
    expect(await paleTexts(page, "[data-testid=\"ws-start\"]")).toEqual([]);
    await hears(page, "It is for my shop");
    await expect(field).toHaveValue("A website. It is for my shop");
    await expect.poll(() => page.evaluate(() => (window as any).ears.length), "after a pause it goes on").toBe(2);
    await hears(page, "with a menu");
    await expect(field, "nothing is sent by itself here").toHaveValue("A website. It is for my shop with a menu");
    expect(api.launched).toEqual([]);
    await start.getByRole("button", { name: "Send" }).click();
    await expect(stop(page), "the conversation goes on aloud").toBeVisible();
    expect(api.launched[0].goal).toBe("A website. It is for my shop with a menu");
    expect(await listening(page)).toBe(1);
    await comes(page, from("lead", "What is its name?"));
    await expect.poll(() => read(page)).toEqual(["What is its name?"]);
  });
}

test("who typed the first message is not read to", async ({ page }) => {
  api.sessions = []; api.messages = [];
  api.vault = [{ id: "c1", label: "my account", provider: "claude-oauth" }];
  await opens(page);
  await page.getByTestId("ws-start").getByRole("textbox").fill("A website");
  await page.getByTestId("ws-start").getByRole("button", { name: "Send" }).click();
  await expect(button(page)).toHaveText("Talk aloud");
  expect(await listening(page)).toBe(0);
});

/** What the page asks the service of the installation, which writes down and reads out. */
async function service(page: Page, words: string, fails = { listen: false, say: "" }) {
  api.speech = { name: "Our voice", listens: true, speaks: true, languages: ["en"] };
  const heard: { language: string | null; sound: Buffer }[] = [], said: string[] = [];
  await page.route("**/api/v1/speech/listen*", (route) => {
    heard.push({ language: new URL(route.request().url()).searchParams.get("language"), sound: route.request().postDataBuffer()! });
    return fails.listen ? route.fulfill({ status: 502, json: { error: "Our voice does not answer." } }) : route.fulfill({ json: { text: words } });
  });
  await page.route("**/api/v1/speech/say", (route) => {
    const { text } = route.request().postDataJSON();
    if (text === fails.say) return route.fulfill({ status: 502, json: { error: "Our voice does not answer." } });
    said.push(text);
    return route.fulfill({ contentType: "audio/mpeg", body: Buffer.from(wav(voice(0.7))) });
  });
  return { heard, said, fails };
}
const LISTENS = "Listening. A short pause sends what you said.";

for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 700 }]) {
  test(`the service of the installation listens and reads, in a browser that can do neither, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    const { heard, said } = await service(page, "Make a page for my shop.");
    await talk(page, { hears: false, speaks: false });
    await button(page).click();
    await expect(state(page)).toHaveText(LISTENS);
    await expect(state(page)).toHaveText("You are speaking.");
    await page.screenshot({ path: info.outputPath("aloud.png") });
    expect(await paleTexts(page, "[data-testid=\"talk-aloud-state\"]")).toEqual([]);
    await expect(page.getByTestId("talk-aloud-state")).toContainText("Our voice turns your speech into text.");
    await expect.poll(() => sent).toEqual(["Make a page for my shop."]);
    expect(heard.length).toBe(1);
    expect(heard[0].language).toBe("en");
    const seconds = (heard[0].sound.length - 44) / 32000;
    expect(heard[0].sound.toString("latin1", 0, 4) + heard[0].sound.readUInt32LE(24)).toBe("RIFF16000");
    expect(seconds, "the sentence with a little silence around it").toBeGreaterThan(1.5);
    expect(seconds).toBeLessThan(2.8);
    await comes(page, from("lead", "What is its name? And which colour?"));
    await expect(state(page)).toHaveText("Reading what lead wrote.");
    await expect(state(page)).toHaveText(LISTENS);
    expect(said).toEqual(["What is its name?", "And which colour?"]);
  });
}

test("the browser helps when the service does not answer", async ({ page }) => {
  const { heard, said, fails } = await service(page, "", { listen: true, say: "And which colour?" });
  await talk(page);
  await button(page).click();
  await expect(state(page)).toHaveText("Our voice does not answer, so your browser listens now. Please say that again. " + LISTENS);
  await expect(page.getByTestId("talk-aloud-state")).toContainText("Your browser turns your speech into text.");
  expect(heard.length).toBe(1);
  await hears(page, "Make a page");
  await expect.poll(() => sent).toEqual(["Make a page"]);
  await expect(state(page)).toHaveText(LISTENS);
  await comes(page, from("lead", "What is its name? And which colour?"));
  // It is left alone for a minute, so the browser reads all of it.
  await expect.poll(() => read(page)).toEqual(["What is its name?"]);
  await ends(page);
  await expect.poll(() => read(page)).toEqual(["What is its name?", "And which colour?"]);
  expect([said, fails.say]).toEqual([[], "And which colour?"]);
});

test("the browser reads the rest when the service stops in the middle", async ({ page }) => {
  const { said } = await service(page, "", { listen: false, say: "And which colour?" });
  await talk(page);
  await button(page).click();
  await comes(page, from("lead", "What is its name? And which colour?"));
  await expect.poll(() => read(page)).toEqual(["And which colour?"]);
  expect(said).toEqual(["What is its name?"]);
});

test("a browser that cannot listen says that the service does not answer, and tries again", async ({ page }) => {
  const { fails } = await service(page, "Make a page.", { listen: true, say: "" });
  await talk(page, { hears: false });
  await button(page).click();
  await expect(state(page)).toHaveText("Our voice does not answer. Try again in a moment.");
  fails.listen = false;
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(state(page), "it is left alone for a minute").toHaveText("Our voice does not answer. Try again in a moment.");
});

test("the browser listens to a language that the service does not know", async ({ page }) => {
  await service(page, "");
  api.speech.languages = ["fr"];
  await talk(page);
  await button(page).click();
  await expect.poll(() => listening(page)).toBe(1);
  await expect(page.getByTestId("talk-aloud-state")).toContainText("Your browser turns your speech into text.");
});

test("without a microphone, or without the right to use it, the page says so", async ({ page }) => {
  await service(page, "");
  await page.addInitScript(() => { navigator.mediaDevices.getUserMedia = () => Promise.reject(new DOMException("no", (window as any).why ?? "NotAllowedError")); });
  await talk(page);
  await button(page).click();
  await expect(state(page)).toHaveText("The browser may not use the microphone. Allow it in the address bar, then try again.");
  await page.evaluate(() => { (window as any).why = "NotFoundError"; });
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(state(page)).toHaveText("There is no microphone.");
});

test("the first message is spoken to the service", async ({ page }) => {
  api.sessions = []; api.messages = [];
  api.vault = [{ id: "c1", label: "my account", provider: "claude-oauth" }];
  await service(page, "It is for my shop.");
  await opens(page, { hears: false });
  const start = page.getByTestId("ws-start");
  await start.getByRole("textbox").fill("A website.");
  await start.getByRole("button", { name: "Speak instead of typing" }).click();
  await expect(start.getByRole("status")).toContainText("You are speaking. Our voice turns your speech into text.");
  await expect(start.getByRole("button", { name: "Send" }), "words are still to come").toBeDisabled();
  await expect(start.getByRole("textbox")).toHaveValue("A website. It is for my shop.");
  await start.getByRole("button", { name: "Send" }).click();
  await expect(stop(page)).toBeVisible();
  expect(api.launched[0].goal).toBe("A website. It is for my shop.");
});

test("what is a sentence", () => {
  const said = (...parts: Float32Array[]) => {
    const all = Float32Array.from(parts.flatMap((p) => [...p])), found: (number | null)[] = [];
    const take = sentences({ onStart() {}, onSentence: (s: Float32Array | null) => found.push(s && Math.round(s.length / 1600) / 10) });
    for (let i = 0; i + 1024 <= all.length; i += 1024) take(all.slice(i, i + 1024));
    return found;
  };
  const fan = (seconds: number, loud: number) => Float32Array.from({ length: seconds * 16000 }, (_, i) => loud * Math.sin(i * 0.7) * (0.9 + 0.1 * Math.sin(i * 0.013)));
  const over = (a: Float32Array, b: Float32Array) => a.map((v, i) => v + (b[i] ?? 0));
  const one = said(silence(1), voice(2), silence(2));
  expect(one.length).toBe(1);
  expect(one[0]).toBeGreaterThan(2); expect(one[0]).toBeLessThan(3);
  expect(said(silence(1), voice(2), silence(0.8), voice(2), silence(2)).length, "a breath does not end it").toBe(1);
  expect(said(silence(1), voice(2), silence(2), voice(1), silence(2)).length).toBe(2);
  expect(said(silence(1), voice(2, 0.02), silence(2)).length, "a quiet voice").toBe(1);
  expect(said(silence(3)), "nobody speaks").toEqual([]);
  expect(said(silence(1), voice(0.1), silence(2)), "a click").toEqual([null]);
  expect(said(silence(1), voice(0.3), silence(2)).filter(Boolean).length, "a short yes").toBe(1);
  const street = said(over(Float32Array.from([...silence(4), ...voice(2), ...silence(3)]), fan(9, 0.02)));
  expect(street.filter(Boolean).length, "beside a fan").toBe(1);
  expect(said(silence(1), voice(130), silence(2)).length, "one that never ends is cut").toBe(2);
});

test("the real program passes the sound on, and keeps the key", async ({ page }) => {
  test.skip(notBuilt, "the program is not built");
  const KEY = "the-key-of-the-voice", asked: { path: string; key?: string; body: Buffer }[] = [];
  const voicePort = await listens(createServer(async (req, res) => {
    const parts: Buffer[] = [];
    for await (const part of req) parts.push(part as Buffer);
    asked.push({ path: req.url!, key: req.headers.authorization, body: Buffer.concat(parts) });
    if (req.url!.endsWith("/transcriptions")) return res.writeHead(200, { "content-type": "application/json" }).end(JSON.stringify({ text: "Make a page." }));
    res.writeHead(200, { "content-type": "audio/mpeg" }).end(Buffer.from(wav(voice(0.7))));
  }));
  const register = mkdtempSync(join(tmpdir(), "agenity-register-"));
  try {
    writeFileSync(join(register, "key"), KEY + "\n");
    writeFileSync(join(register, "voice.yaml"), `version: agenity.org/v1
kind: provider
id: voice
name: Our voice
account: voice-key
offers: {openai-audio: "http://127.0.0.1:${voicePort}/v1"}
speech: {listen: ear, speak: mouth, voices: [anna], languages: [en], key_file: ${join(register, "key")}}
`);
    const a = await agenity("local", { AGENITY_REGISTER_DIR: register }), seen: string[] = [];
    page.on("response", async (r) => { if (/json|script|html/.test(r.headers()["content-type"] || "")) seen.push(await r.text().catch(() => "")); });
    await dashboard(page, a, `http://127.0.0.1:${a.port}`);
    await page.getByRole("tab", { name: "Talk" }).click();
    await button(page).click(soon);
    await expect(state(page)).toHaveText("You are speaking.", soon);
    await expect(page.getByTestId("talk-aloud-state").locator("q")).toHaveText("Make a page.", soon);
    await expect(page.getByTestId("transcript-row").last()).toContainText("Make a page.", soon);
    const [sound] = asked;
    expect([sound.path, sound.key]).toEqual(["/v1/audio/transcriptions", "Bearer " + KEY]);
    for (const part of ["name=\"model\"\r\n\r\near\r\n", "name=\"language\"\r\n\r\nen\r\n", "RIFF"]) expect(sound.body.toString("latin1")).toContain(part);
    const answer = await fetch(`http://127.0.0.1:${a.port}/api/v1/teams/default/messages`, { method: "POST", headers: { Authorization: "Bearer " + a.token, "content-type": "application/json" }, body: JSON.stringify({ author: "mine", body: "What is its name?" }) });
    expect(answer.status, await answer.text()).toBeLessThan(300);
    await expect.poll(() => asked.filter((x) => x.path === "/v1/audio/speech").map((x) => JSON.parse(x.body.toString()).input), soon).toEqual(["What is its name?"]);
    await expect(state(page)).toHaveText(LISTENS, soon);
    expect(seen.join("\n"), "the key stays in the daemon").not.toContain(KEY);
    expect(seen.length).toBeGreaterThan(5);
  } finally { rmSync(register, { recursive: true, force: true }); }
});
