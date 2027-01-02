// The service that Nozcast servers ask for the latest version, once a day. It counts them as they pass, without
// knowing any: a message only adds one to the numbers of the day. The address it comes from is never read.

const uses = ["web", "pwa", "android"];
const number = /^\d{1,3}\.\d{1,3}\.\d{1,3}$/;
const week = /^20\d\d-W(0[1-9]|[1-4]\d|5[0-3])$/;
const longest = 1000; // characters of a message
const stale = 30 * 60 * 1000; // the latest version is asked to GitHub again after this time

export default {
  async fetch(request, env) {
    const { pathname, searchParams } = new URL(request.url);
    if (request.method === "POST" && pathname === "/v1/check") return check(request, env);
    if (request.method === "GET" && pathname === "/v1/counts") return counts(request, env, searchParams.get("since") ?? "");
    return new Response("Not found\n", { status: 404 });
  },
};

// check counts a message and answers with the latest version, or "" when it is not known.
async function check(request, env) {
  const said = read(await request.text());
  if (!said) return new Response("Not a message of a Nozcast server\n", { status: 400 });
  const day = new Date().toISOString().slice(0, 10);
  await env.DB.prepare(`INSERT INTO counts (day, what, label, n) VALUES ${said.map(() => "(?, ?, ?, 1)").join(", ")} ON CONFLICT DO UPDATE SET n = n + 1`)
    .bind(...said.flatMap(([what, label]) => [day, what, label])).run();
  return Response.json({ latest: await latest(env) });
}

// read returns what a message adds one to, or null when it is not a message.
function read(text) {
  if (text.length > longest) return null;
  let m;
  try {
    m = JSON.parse(text);
  } catch {
    return null;
  }
  const { version, used = [], install_week } = m ?? {};
  if (typeof version !== "string" || !number.test(version) || !Array.isArray(used)) return null;
  const said = [["server", version], ...uses.filter((use) => used.includes(use)).map((use) => [use, version])];
  if (m.first_ever === true) said.push(["first", version]);
  if (m.first_of_week === true) said.push(["week", version]);
  if (m.first_of_month === true) said.push(["month", version]);
  if (install_week !== undefined) {
    if (typeof install_week !== "string" || !week.test(install_week)) return null;
    said.push(["install_week", install_week]);
  }
  return said;
}

// latest returns the latest version. When GitHub does not give it, the one before stays.
async function latest(env) {
  const known = await env.DB.prepare("SELECT version, asked_at FROM latest").first();
  if (Date.now() - known.asked_at < stale) return known.version;
  let version = known.version;
  try {
    const res = await fetch(env.LATEST_URL, { headers: { "User-Agent": "nozcast-collector" }, signal: AbortSignal.timeout(5000) });
    const text = (await res.text()).trim();
    if (res.ok && number.test(text)) version = text;
  } catch { /* the next try is in half an hour */ }
  await env.DB.prepare("UPDATE latest SET version = ?, asked_at = ?").bind(version, Date.now()).run();
  return version;
}

// counts returns the numbers of each day from since on, to whoever has the token.
async function counts(request, env, since) {
  if (!env.READ_TOKEN || !(await same(request.headers.get("Authorization") ?? "", "Bearer " + env.READ_TOKEN))) return new Response("Wrong token\n", { status: 401 });
  const { results } = await env.DB.prepare("SELECT day, what, label, n FROM counts WHERE day >= ? ORDER BY day, what, label").bind(since).all();
  return Response.json({ counts: results });
}

// same compares two texts in a time that says nothing about them.
async function same(a, b) {
  const [x, y] = await Promise.all([a, b].map((text) => crypto.subtle.digest("SHA-256", new TextEncoder().encode(text))));
  return crypto.subtle.timingSafeEqual(x, y);
}
