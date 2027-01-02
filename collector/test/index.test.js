import assert from "node:assert/strict";
import { createServer } from "node:http";
import { after, before, beforeEach, test } from "node:test";
import { createTestHarness } from "wrangler";

// github stands for the file that holds the latest version.
const github = { answer: "", status: 200, asked: 0 };
const files = createServer((_, res) => {
  github.asked++;
  res.writeHead(github.status).end(github.answer);
});
const server = createTestHarness();
let db;

before(async () => {
  await new Promise((done) => files.listen(0, "127.0.0.1", done));
  await server.update({
    workers: [{
      configPath: new URL("../wrangler.jsonc", import.meta.url),
      vars: { LATEST_URL: `http://127.0.0.1:${files.address().port}/version.txt` },
      secrets: { READ_TOKEN: "a-token" },
    }],
  });
  await server.listen();
  const worker = server.getWorker();
  await worker.applyD1Migrations("DB");
  db = (await worker.getEnv()).DB;
});
after(async () => {
  await server.close();
  files.close();
});
beforeEach(async () => {
  Object.assign(github, { answer: "0.18.0\n", status: 200, asked: 0 });
  await db.batch([db.prepare("DELETE FROM counts"), db.prepare("UPDATE latest SET version = '', asked_at = 0")]);
});

const send = (message, init = {}) =>
  server.fetch("/v1/check", { method: "POST", body: typeof message === "string" ? message : JSON.stringify(message), ...init });
const counted = async () => {
  const { results } = await db.prepare("SELECT what, label, n FROM counts ORDER BY what, label").all();
  return Object.fromEntries(results.map((r) => [`${r.what} ${r.label}`, r.n]));
};

test("a message gets the latest version and adds one to what it says", async () => {
  const res = await send({
    version: "0.17.5", used: ["web", "android"], first_ever: true, first_of_week: true, first_of_month: false, install_week: "2027-W01",
  });
  assert.equal(res.status, 200);
  assert.deepEqual(await res.json(), { latest: "0.18.0" });
  assert.deepEqual(await counted(), {
    "android 0.17.5": 1, "first 0.17.5": 1, "install_week 2027-W01": 1, "server 0.17.5": 1, "web 0.17.5": 1, "week 0.17.5": 1,
  });
  const { results } = await db.prepare("SELECT DISTINCT day FROM counts").all();
  assert.deepEqual(results, [{ day: new Date().toISOString().slice(0, 10) }]);
});

test("messages add up by version", async () => {
  await send({ version: "0.18.0", used: ["web", "web"] });
  await send({ version: "0.18.0", used: [], first_of_month: true });
  await send({ version: "0.18.1" });
  assert.deepEqual(await counted(), { "month 0.18.0": 1, "server 0.18.0": 2, "server 0.18.1": 1, "web 0.18.0": 1 });
});

test("what is not a message is refused and counts nothing", async () => {
  for (const bad of ["", "{", "null", "[]", {}, { version: "dev" }, { version: "1.2.3-rc1" }, { version: ["1.2.3"] },
    { version: "1.2.3", used: "web" }, { version: "1.2.3", install_week: "2027-W99" }, { version: "1.2.3", more: "x".repeat(1000) }]) {
    assert.equal((await send(bad)).status, 400, JSON.stringify(bad).slice(0, 60));
  }
  assert.deepEqual(await counted(), {});
  assert.equal(github.asked, 0);
});

test("a use that is not known yet is left out", async () => {
  assert.equal((await send({ version: "0.18.0", used: ["watch", "pwa"], first_ever: "yes" })).status, 200);
  assert.deepEqual(await counted(), { "pwa 0.18.0": 1, "server 0.18.0": 1 });
});

test("GitHub is asked again after half an hour only", async () => {
  await send({ version: "0.18.0" });
  await send({ version: "0.18.0" });
  assert.equal(github.asked, 1);
  github.answer = "0.19.0";
  await db.prepare("UPDATE latest SET asked_at = asked_at - 30 * 60 * 1000").run();
  assert.deepEqual(await (await send({ version: "0.18.0" })).json(), { latest: "0.19.0" });
  assert.equal(github.asked, 2);
});

test("when GitHub fails, the message counts and the last version stays", async () => {
  Object.assign(github, { status: 500 });
  assert.deepEqual(await (await send({ version: "0.18.0" })).json(), { latest: "" });
  await db.prepare("UPDATE latest SET version = '0.18.0', asked_at = 0").run();
  for (const [status, answer] of [[404, "0.19.0"], [200, "<html>0.19.0</html>"]]) {
    Object.assign(github, { status, answer });
    await db.prepare("UPDATE latest SET asked_at = 0").run();
    assert.deepEqual(await (await send({ version: "0.18.0" })).json(), { latest: "0.18.0" });
  }
  await send({ version: "0.18.0" });
  assert.equal(github.asked, 3); // a failure waits for half an hour too
  assert.deepEqual(await counted(), { "server 0.18.0": 4 });
});

test("nothing is kept about who sent a message", async () => {
  await send({ version: "0.18.0", used: ["web"], hostname: "secret-home" }, { headers: { "CF-Connecting-IP": "203.0.113.7", "User-Agent": "secret-agent" } });
  const tables = await db.prepare("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT IN ('_cf_METADATA', 'd1_migrations', 'sqlite_sequence')").all();
  assert.deepEqual(tables.results.map((t) => t.name).sort(), ["counts", "latest"]);
  const kept = JSON.stringify([await db.prepare("SELECT * FROM counts").all(), await db.prepare("SELECT * FROM latest").all()]);
  assert.doesNotMatch(kept, /secret|203\.0\.113/);
});

test("the counts are for whoever has the token", async () => {
  await send({ version: "0.18.0" });
  await db.prepare("INSERT INTO counts VALUES ('2026-01-01', 'server', '0.18.0', 5)").run();
  const read = (query, token) => server.fetch("/v1/counts" + query, token === undefined ? {} : { headers: { Authorization: token } });
  for (const token of [undefined, "", "Bearer ", "Bearer wrong", "a-token"]) assert.equal((await read("", token)).status, 401, token);
  const day = new Date().toISOString().slice(0, 10);
  const res = await read("?since=" + day, "Bearer a-token");
  assert.equal(res.status, 200);
  assert.deepEqual(await res.json(), { counts: [{ day, what: "server", label: "0.18.0", n: 1 }] });
  assert.equal((await (await read("", "Bearer a-token")).json()).counts.length, 2);
});

test("nobody reads the counts as long as no token is set", async () => {
  const bare = createTestHarness({ workers: [{ configPath: new URL("../wrangler.jsonc", import.meta.url) }] });
  await bare.listen();
  const res = await bare.fetch("/v1/counts", { headers: { Authorization: "Bearer undefined" } });
  await bare.close();
  assert.equal(res.status, 401);
});

test("there is nothing else", async () => {
  for (const [method, path] of [["GET", "/"], ["GET", "/v1/check"], ["POST", "/v1/counts"], ["POST", "/v1/check/"]]) {
    assert.equal((await server.fetch(path, { method, body: method === "POST" ? "{}" : undefined })).status, 404, method + " " + path);
  }
  assert.deepEqual(await counted(), {});
});
