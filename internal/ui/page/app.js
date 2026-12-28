"use strict";
const $ = (s, in_ = document) => in_.querySelector(s);
const colors = ["#4F6BED", "#2FA37A", "#E09F1F", "#D6455D", "#8B5CF6", "#0EA5B7", "#D9468F", "#64748B"];
let texts = {}, busy = false, toastTimer;

const t = (key, arg = "") => (texts[key] ?? key).replaceAll("{0}", arg);

// Every text goes through textContent: names and folders are never read as HTML.
function el(tag, props = {}, ...children) {
  const e = document.createElement(tag);
  Object.assign(e, props);
  e.append(...children);
  return e;
}

async function call(path, body) {
  let r;
  try {
    r = await fetch("/api/" + path, body === undefined ? {} : { method: "POST", body: JSON.stringify(body) });
  } catch {
    throw new Error(t("closed"));
  }
  if (r.status === 403) throw new Error(t("closed"));
  const v = await r.json();
  if (!r.ok) throw new Error(t(v.key, v.arg));
  return v;
}

function toast(text) {
  $("#toast").textContent = text;
  $("#toast").classList.add("show");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => $("#toast").classList.remove("show"), 6000);
}

async function run(work) {
  if (busy) return;
  busy = true;
  try { await work(); } catch (e) { toast(e.message); } finally { busy = false; }
}

function ask(title, text, go) {
  const d = $("#ask");
  $("h2", d).textContent = title;
  $("p", d).textContent = text;
  $(".main", d).textContent = go;
  d.returnValue = "";
  $(".cancel", d).onclick = () => d.close("");
  $(".main", d).onclick = () => d.close("yes");
  d.showModal();
  $(".cancel", d).focus();
  return new Promise((done) => d.addEventListener("close", () => done(d.returnValue === "yes"), { once: true }));
}

function card(p) {
  const when = p.lastLaunch ? t("last", new Date(p.lastLaunch).toLocaleString(document.documentElement.lang, { dateStyle: "medium", timeStyle: "short" })) : t("never");
  const button = (key, path, hint) => el("button", { textContent: t(key), title: hint ? t(hint) : "", onclick: () => run(async () => { await call(path, { id: p.id }); toast(t("starting")); }) });
  const open = button(p.running ? "show" : "open", "open");
  open.className = "main";
  return el("li", {},
    el("div", { className: "who" },
      el("img", { src: "/icon/" + p.id + "?" + encodeURIComponent(p.name + p.color + p.iconType), alt: "" }),
      el("div", {}, el("strong", { textContent: p.name, title: p.name }), el("span", { className: "meta", textContent: p.note || p.email }),
        el("span", { className: p.running ? "meta on" : "meta", textContent: p.running ? t("running") : when })),
      el("button", { className: "quiet", textContent: t("edit"), ariaLabel: t("edit") + " " + p.name, onclick: () => edit(p) })),
    el("div", { className: "row" }, open, button("web", "web", "webHint"), button("code", "code", "codeHint")));
}

let shown = "";
async function refresh() {
  const s = await call("state");
  const now = JSON.stringify(s);
  if (now === shown) return;
  shown = now;
  if (s.link) return choose(s);
  $("#list").replaceChildren(...s.profiles.map(card));
  $("#empty").hidden = s.profiles.length > 0;
  $("#links").hidden = s.linksActive || s.profiles.length === 0;
  $("#sync").disabled = $("#undo").disabled = s.profiles.length === 0;
  $("#sync").dataset.open = s.usualOpen ? "1" : "";
  $("#claude").textContent = s.claude ? t("claude", s.claude) : t("err.noClaude");
}

function choose(s) {
  document.body.classList.add("choose");
  $("header p").textContent = t(s.login ? "loginTitle" : "linkTitle");
  const send = (id) => run(async () => {
    await call("link", { id });
    $("#list").replaceChildren();
    $("header p").textContent = t("linkDone");
    clearInterval(timer);
    window.close();
  });
  const items = s.profiles.map((p) => ({ id: p.id, name: p.name })).concat({ id: "", name: t("usual") });
  $("#list").replaceChildren(...items.map((i) => el("button", { textContent: i.name, onclick: () => send(i.id) })));
  $("#list button").focus();
}

const base64 = (file) => new Promise((done, fail) => {
  const r = new FileReader();
  r.onload = () => done(r.result.slice(r.result.indexOf(",") + 1));
  r.onerror = () => fail(new Error(t("err.picture")));
  r.readAsDataURL(file);
});

async function edit(p) {
  const d = $("#editor"), f = $("form", d), f_ = f.elements;
  const problem = $(".problem", d), submit = $("[type=submit]", d);
  $("h2", d).textContent = p ? t("edit") + " · " + p.name : t("new");
  submit.textContent = t(p ? "save" : "create");
  $("#remove").hidden = !p;
  problem.textContent = "";
  f_.name.value = p?.name ?? "";
  f_.note.value = p?.note ?? "";
  f_.workdir.value = p?.workDir ?? "";
  f_.desktop.checked = p?.desktopShortcut ?? true;
  f_.menu.checked = p?.startMenuShortcut ?? true;
  f_.picture.value = "";
  f_.icon.value = p?.iconType === "picture" ? "picture" : "initials";
  const color = (p?.color ?? colors[0]).toUpperCase();
  $("#colors").replaceChildren(...[...new Set([...colors, color])].map((c) => {
    const i = el("input", { type: "radio", name: "color", value: c, checked: c === color, ariaLabel: c });
    i.style.background = c;
    return i;
  }));
  const pictureShown = () => { f_.picture.hidden = f_.icon.value !== "picture"; };
  f.onchange = pictureShown;
  pictureShown();

  let projects = null;
  $("#projects").replaceChildren();
  $("#projects-hint").textContent = t("projectsLoading");
  d.showModal();
  f_.name.focus();
  $(".cancel", d).onclick = () => d.close();
  const token = (d.token = {});
  call("projects?id=" + encodeURIComponent(p?.id ?? "")).then((list) => {
    if (d.token !== token) return;
    projects = list;
    $("#projects-hint").textContent = t(list.length ? "projectsHint" : "projectsNone");
    $("#projects").replaceChildren(...list.map((q) => {
      const box = el("input", { type: "checkbox", value: q.key, disabled: q.isolated, checked: !q.isolated && (p?.projects ?? []).includes(q.key) });
      return el("label", { className: q.isolated ? "line off" : "line", title: q.root }, box, el("span", {}, q.name + " ", el("small", { textContent: q.isolated ? t("isolated") : t("sessions", q.sessions) })));
    }));
  }, (e) => { if (d.token === token) $("#projects-hint").textContent = e.message; });

  $("#remove").onclick = () => run(async () => {
    d.close();
    if (!await ask(t("delete"), t("deleteAsk", p.name), t("delete"))) return;
    await call("delete", { id: p.id });
    toast(t("deleted"));
    await refresh();
  });
  f.onsubmit = (e) => {
    e.preventDefault();
    if (submit.disabled) return;
    submit.disabled = true;
    (async () => {
      const file = f_.picture.files[0];
      // A project that is not listed (unplugged disk) or isolated keeps the choice made before.
      const listed = new Set((projects ?? []).filter((q) => !q.isolated).map((q) => q.key));
      const chosen = projects && [...(p?.projects ?? []).filter((k) => !listed.has(k)), ...[...$("#projects").querySelectorAll("input:checked")].map((i) => i.value)];
      await call("save", {
        id: p?.id ?? "", name: f_.name.value, note: f_.note.value, color: f_.color.value, workDir: f_.workdir.value, iconType: f_.icon.value,
        picture: f_.icon.value === "picture" && file ? await base64(file) : null, desktop: f_.desktop.checked, startMenu: f_.menu.checked, projects: chosen,
      });
      d.close();
      toast(t(p?.running ? "savedOpen" : "saved"));
      await refresh();
    })().catch((x) => { problem.textContent = x.message; }).finally(() => { submit.disabled = false; });
  };
}

$("#new").onclick = () => edit(null);
$("#sync").onclick = () => run(async () => {
  if ($("#sync").dataset.open && !await ask(t("sync"), t("syncAsk"), t("syncGo"))) return;
  toast(t("working"));
  const r = await call("sync", {});
  const n = r.added + r.updated + r.environments;
  toast(n ? t("synced", n) : t("upToDate"));
});
$("#undo").onclick = () => run(async () => {
  const more = $("#sync").dataset.open ? "\n\n" + t("syncAsk") : "";
  if (!await ask(t("undo"), t("undoAsk") + more, t("undo"))) return;
  toast(t("working"));
  await call("undo", {});
  toast(t("undone"));
});
$("#links-go").onclick = () => run(async () => { 
  // Where the system has a settings page, the user finishes there.
  if (await call("links", {})) toast(t("linksDone")); else await ask(t("linksGo"), t("linksSteps"), "OK");
  await refresh();
});

let timer;
(async () => {
  texts = await call("texts");
  document.documentElement.lang = texts.name === "Nom" ? "fr" : "en";
  for (const e of document.querySelectorAll("[data-t]")) e.textContent = t(e.dataset.t);
  for (const e of document.querySelectorAll("[data-hint]")) e.title = t(e.dataset.hint);
  await refresh();
  const beat = () => { call("ping", {}).catch(() => {}); if (!document.hidden && !$("dialog[open]")) refresh().catch((e) => toast(e.message)); };
  beat();
  timer = setInterval(beat, 5000);
  addEventListener("pagehide", () => fetch("/api/bye", { method: "POST", body: "{}", keepalive: true }));
})().catch((e) => toast(e.message || "Alvéole"));
