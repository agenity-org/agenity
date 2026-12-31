// What the rules of internal/safety/rules/own/web.yaml are tried on, see go.go beside it. It is never built.
import { exec, execFile } from "node:child_process";
import fs from "node:fs";

export function code(text: string) {
  eval(text); // finds: js-runs-text-as-code
  new Function("a", text)(1); // finds: js-runs-text-as-code

  eval("1 + 1");
  JSON.parse(text);
  retrieval(text);
}

export function shell(name: string) {
  exec(`ls ${name}`); // finds: js-shell-with-a-value-in-it
  exec("ls " + name, () => {}); // finds: js-shell-with-a-value-in-it

  exec("ls | wc -l");
  exec("ls " + "| wc -l");
  execFile("ls", [name]);
}

export async function sql(db: any, name: string, table: string, order: string) {
  await db.query(`SELECT * FROM people WHERE name = '${name}'`); // finds: js-sql-with-a-value-in-it
  await db.query("SELECT * FROM people WHERE name = '" + name + "'"); // finds: js-sql-with-a-value-in-it
  await db.execute(`insert into people values ('${name}', 1)`); // finds: js-sql-with-a-value-in-it

  await db.query("SELECT * FROM people WHERE name = $1", [name]);
  await db.query(`SELECT * FROM ${table} WHERE name = $1`, [name]);
  await db.query(`SELECT * FROM people WHERE name = $1 ORDER BY ${order}`, [name]);
  await db.query(sqlTag`SELECT * FROM people WHERE name = ${name}`);
  /a(b)/.exec("select = " + name);
}

export function page(el: HTMLElement, req: any, res: any, text: string) {
  el.innerHTML = location.hash.slice(1); // finds: js-page-made-of-a-request
  const q = new URLSearchParams(window.location.search).get("q");
  el.insertAdjacentHTML("beforeend", "<b>" + q + "</b>"); // finds: js-page-made-of-a-request
  res.send(`<h1>${req.query.name}</h1>`); // finds: js-page-made-of-a-request

  el.textContent = location.hash;
  el.innerHTML = DOMPurify.sanitize(location.hash);
  el.innerHTML = "<b>fixed</b>";
  el.innerHTML = markdown(text);
  res.send(`<h1>${escapeHtml(req.query.name)}</h1>`);
}

export function certificates(https: any, ca: string) {
  https.request({ host: "a", rejectUnauthorized: false }); // finds: js-believes-any-certificate
  process.env.NODE_TLS_REJECT_UNAUTHORIZED = "0"; // finds: js-believes-any-certificate

  https.request({ host: "a", rejectUnauthorized: true, ca });
}

export async function files(req: any, res: any, url: URL) {
  fs.readFileSync("/srv/files/" + req.query.name); // finds: js-file-or-address-chosen-by-a-request
  await fetch(req.body.address); // finds: js-file-or-address-chosen-by-a-request
  const at = url.searchParams.get("next");
  await fetch(at); // finds: js-file-or-address-chosen-by-a-request

  fs.readFileSync("/srv/files/" + path.basename(req.query.name));
  await fetch("/api/people?name=" + encodeURIComponent(req.query.name));
  await fetch("/api/people", { method: "POST", body: req.body.name });
}

export function tokens(jwt: any, token: string, key: string) {
  jwt.verify(token, key, { algorithms: ["HS256", "none"] }); // finds: js-token-without-a-signature
  jwt.verify(token, null); // finds: js-token-without-a-signature

  jwt.verify(token, key, { algorithms: ["ES256"] });
}
