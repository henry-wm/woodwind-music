const t = (text) => text;
let releaseDetails;
const details = new Promise((resolve) => { releaseDetails = resolve; });
let recentCalls = 0;

function signedIn() { return Boolean(host.storage.get("auth")?.token); }
export function account() {
  return signedIn() ? { id: String(host.storage.get("auth").userid), name: "Fixture account" } : null;
}
export function signOut() { host.storage.remove("auth"); }
export function allowDetails() { releaseDetails(); }
export async function recent() {
  recentCalls++;
  if (host.storage.get("holdDetails")) await details;
  return [{ id: "history", name: "Online history " + recentCalls }];
}
async function claimVip() {
  if (host.storage.get("holdDetails")) await details;
  return "VIP";
}
async function dailyTracks() {
  if (host.storage.get("offline")) throw new Error("offline fixture");
  return [{ id: "day", name: "Fresh daily" }];
}
async function recommendedPlaylists() { return [{ id: "p", name: "Fresh playlist" }]; }
async function newSongs() { return []; }

export async function home() {
  const vip = await claimVip(false).catch(() => null);
  const [daily, lists, fresh, played] = await Promise.all([
    dailyTracks().catch(() => []),
    recommendedPlaylists().catch(() => []),
    newSongs().catch(() => []),
    signedIn() ? recent().catch(() => []) : [],
  ]);
  const sections = [];
  if (played.length) sections.push({ title: t("Recently played"), tracks: played.slice(0, 10), morePage: "recent" });
  if (daily.length) sections.push({ title: t("Daily picks"), tracks: daily, morePage: "daily" });
  if (lists.length) sections.push({ title: t("Recommended playlists"), playlists: lists });
  if (fresh.length) sections.push({ title: t("New songs"), tracks: fresh, morePage: "new" });
  sections.push({ title: "Explore", links: [{ title: "Charts", page: "charts" }] });
  return { title: "Kugou fixture", subtitle: vip || undefined, sections };
}

export async function browse() { return {}; }
