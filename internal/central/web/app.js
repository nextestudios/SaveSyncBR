"use strict";
const $ = (id) => document.getElementById(id);
const escapeHTML = (v) =>
  String(v ?? "").replace(
    /[&<>"']/g,
    (m) =>
      ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[
        m
      ],
  );
const date = (s) =>
  new Date(s).toLocaleString("pt-BR", {
    dateStyle: "short",
    timeStyle: "short",
  });
const size = (n) =>
  n < 1024
    ? n + " B"
    : n < 1048576
      ? (n / 1024).toFixed(1) + " KB"
      : (n / 1048576).toFixed(1) + " MB";
const option = (value, label) =>
  '<option value="' +
  escapeHTML(value) +
  '">' +
  escapeHTML(label) +
  "</option>";
const stores = [
  "Local",
  "Steam",
  "Epic Games",
  "GOG",
  "Xbox Game Pass",
  "Ubisoft Connect",
  "EA App",
  "Portátil",
  "Outra",
];
const initials = {
  crimson: "CD",
  control: "CR",
  phantom: "Ø",
  dawn: "DW",
  pragmata: "PR",
  bond: "007",
  custom: "+",
};
let lib,
  active,
  editing,
  remote = [],
  extra = [],
  owners = new Map(),
  address = "",
  report,
  timer,
  revision = 0;
const selected = () => lib.games.find((g) => g.ID === active);
const template = (k) => lib.templates.find((t) => t.Key === k);
const prefix = "preset-";
const normalized = (value) =>
  String(value ?? "")
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^\p{L}\p{N}]+/gu, " ")
    .trim();
const countText = (n) => n + (n === 1 ? " save" : " saves");
function ownerLabel(uid) {
  const label = owners.get(String(uid));
  return label ? label + " · " + uid : "ID " + uid;
}
function sameGame(g, v) {
  if (g.Title) return g.Title === v.title_id;
  const name = normalized(v.title_name);
  const words = {
    crimson: "crimson desert",
    phantom: "phantom blade",
    control: "control resonant",
    dawn: "blood of dawnwalker",
    pragmata: "pragmata",
    bond: "first light",
  };
  const key = words[g.Profile] || normalized(g.Name);
  return !!key && name.includes(key);
}
function forOwner(v) {
  return !$("owner").value || String(v.uid) === $("owner").value;
}
function expandPS5(open) {
  $("catalog").hidden = !open;
  $("togglePS5").textContent = open ? "Recolher" : "Expandir";
  $("togglePS5").setAttribute("aria-expanded", String(open));
}
function renderPS5() {
  const source = $("psSource").value;
  const rowsForSource =
    source === "ps5" ? remote : extra.filter((v) => v.source === source);
  const terms = normalized($("searchPS5").value).split(" ");
  const grouped = new Map();
  let count = 0;
  for (const v of rowsForSource) {
    if (!forOwner(v)) continue;
    const searchable = normalized(
      [v.title_name, v.title_id, v.save_name, ownerLabel(v.uid)].join(" "),
    );
    if (!terms.every((term) => searchable.includes(term))) continue;
    const key = v.title_id || v.title_name || "Sem título";
    if (!grouped.has(key)) grouped.set(key, []);
    grouped.get(key).push(v);
    count++;
  }
  const groups = [...grouped.values()].sort((a, b) =>
    String(a[0].title_name || a[0].title_id).localeCompare(
      String(b[0].title_name || b[0].title_id),
      "pt-BR",
      { numeric: true },
    ),
  );
  $("found").textContent =
    countText(count) +
    " de " +
    rowsForSource.length +
    " · " +
    groups.length +
    (groups.length === 1 ? " jogo" : " jogos");
  $("psList").innerHTML =
    groups
      .map((group) => {
        const game = group[0];
        const rows = group
          .map(
            (v) =>
              '<div class="file"><span>' +
              escapeHTML(v.save_name) +
              (source === "backup" || source === "usb"
                ? " · " + escapeHTML(v.type.toUpperCase())
                : "") +
              "</span><span>" +
              escapeHTML(ownerLabel(v.uid)) +
              "</span></div>",
          )
          .join("");
        return (
          "<details" +
          (groups.length <= 3 ? " open" : "") +
          "><summary><strong>" +
          escapeHTML(game.title_name || "Jogo sem nome") +
          "</strong> <span>" +
          escapeHTML(game.title_id) +
          "</span><b>" +
          countText(group.length) +
          "</b></summary>" +
          rows +
          "</details>"
        );
      })
      .join("") ||
    "<p>" +
      (rowsForSource.length
        ? "Nenhum save encontrado com esses filtros."
        : "O Garlic não listou saves nesta origem.") +
      "</p>";
  $("psList").scrollTop = 0;
}
function renderMatches() {
  const node = $("matches");
  if (!node || !address) return;
  const g = entries().find((x) => x.ID === active);
  const matches = remote.filter((v) => forOwner(v) && sameGame(g, v));
  node.innerHTML =
    "<h3>No PS5 · " +
    countText(matches.length) +
    "</h3>" +
    (matches.length
      ? '<div class="matchRows">' +
        matches
          .map(
            (v) =>
              '<div class="file"><span>' +
              escapeHTML(v.save_name) +
              "<p>" +
              escapeHTML(v.title_id) +
              "</p></span><span>" +
              escapeHTML(ownerLabel(v.uid)) +
              "</span></div>",
          )
          .join("") +
        "</div>"
      : "<p>Nenhum save interno de PS5 correspondente. Confira o usuário e o ID do jogo. Se ainda não houver progresso, salve uma vez no PS5, feche o jogo e clique em Atualizar.</p>");
  const dest = $("remote");
  if (!dest) return;
  const verified = matches.filter((v) => !v.catalog_name);
  if (verified.length !== matches.length)
    node.innerHTML +=
      '<p class="note">O catálogo identificou títulos sem nome no Garlic. Esses slots ficam disponíveis apenas para consulta.</p>';
  dest.innerHTML =
    option(
      "",
      verified.length
        ? "Selecione um slot e usuário"
        : "Nenhum save correspondente",
    ) +
    verified
      .map((v) =>
        option(
          remote.indexOf(v),
          [v.title_name, v.title_id, v.save_name, ownerLabel(v.uid)].join(
            " · ",
          ),
        ),
      )
      .join("");
  $("export").disabled = $("preview").disabled = !verified.length;
}
function ownerChanged() {
  renderPS5();
  renderMatches();
}
$("owner").onchange = ownerChanged;
$("psSource").onchange = () => {
  renderOwners($("owner").value);
  renderPS5();
};
$("searchPS5").oninput = renderPS5;
$("togglePS5").onclick = () => expandPS5($("catalog").hidden);
$("clearPS5").onclick = () => {
  $("owner").value = "";
  $("searchPS5").value = "";
  ownerChanged();
};
function message(text) {
  const dialog = [...document.querySelectorAll("dialog[open]")].pop();
  const node = $("alert");
  if (dialog) dialog.prepend(node);
  else document.querySelector(".layout").before(node);
  node.hidden = !text;
  node.textContent = text;
}
function notify(text) {
  clearTimeout(timer);
  $("toast").textContent = text;
  $("toast").hidden = false;
  timer = setTimeout(() => ($("toast").hidden = true), 4200);
}
async function run(fn, button) {
  message("");
  if (button) button.disabled = true;
  try {
    await fn();
  } catch (e) {
    message(e.message);
  } finally {
    if (button) button.disabled = false;
  }
}
async function post(data, url = "/api") {
  const res = await fetch(url, {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-SaveSync": "local" },
    body: JSON.stringify(data),
  });
  if (!res.headers.get("Content-Type")?.includes("application/json"))
    throw Error("Não foi possível abrir a pasta ou acessar o serviço local.");
  const json = await res.json();
  if (!res.ok) throw Error(json.error || "Operação interrompida.");
  return json;
}
const api = (Op, fields = {}) => post({ Op, Game: { ID: active }, ...fields });
function entries() {
  return [
    ...lib.games,
    ...lib.templates
      .filter(
        (t) =>
          t.Key !== "custom" && !lib.games.some((g) => g.Profile === t.Key),
      )
      .map((t) => ({
        ID: prefix + t.Key,
        Name: t.Name,
        Profile: t.Key,
        Store: t.Candidates?.length ? "Pasta encontrada" : "Configurar pasta",
      })),
  ];
}
function renderList() {
  const filter = $("filter").value.toLowerCase();
  $("games").innerHTML =
    entries()
      .filter((g) => (g.Name + " " + g.Store).toLowerCase().includes(filter))
      .map(
        (g) =>
          '<button class="tile ' +
          (g.ID === active ? "active" : "") +
          '" data-game="' +
          g.ID +
          '"><b class="mark ' +
          g.Profile +
          '">' +
          initials[g.Profile] +
          "</b><span><strong>" +
          escapeHTML(g.Name) +
          "</strong><p>" +
          escapeHTML(g.Store) +
          "</p></span></button>",
      )
      .join("") || "<p>Nenhum jogo encontrado.</p>";
}
async function refresh(id) {
  lib = await api("library");
  $("root").textContent = "Dados locais · " + lib.root;
  if (lib.warning) message(lib.warning);
  $("profile").innerHTML = lib.templates
    .map((t) => option(t.Key, t.Name))
    .join("");
  $("store").innerHTML = stores.map((t) => option(t, t)).join("");
  await show(entries().some((g) => g.ID === id) ? id : entries()[0].ID);
}
function candidates(t) {
  return (t.Candidates || [])
    .map(
      (c, i) =>
        '<button class="wide" type="button" data-path="' +
        i +
        '">' +
        escapeHTML(c.Store) +
        " · " +
        date(c.Changed) +
        "<p>" +
        escapeHTML(c.Folder) +
        "</p></button>",
    )
    .join("");
}
function mappingInfo(key) {
  return ["crimson", "control", "phantom"].includes(key)
    ? "Transferência experimental. A prévia verifica os nomes e compara os arquivos. Só o jogo pode confirmar se o progresso carrega."
    : "Backup local disponível. A transferência deste perfil ainda não foi implementada.";
}
function suggestions(fill) {
  const t = template($("profile").value);
  if (fill) {
    $("name").value = t.Key === "custom" ? "" : t.Name;
    $("folder").value = "";
    $("title").value = "";
    $("exe").value = "";
  }
  $("suggestions").innerHTML = t.Candidates?.length
    ? "<p>Escolha uma pasta detectada ou informe outra abaixo.</p>" +
      candidates(t)
    : "";
  $("hint").textContent = mappingInfo(t.Key);
}
function choose(i) {
  const c = template($("profile").value).Candidates[i];
  $("folder").value = c.Folder;
  $("store").value = c.Store;
}
function editor(key, g) {
  editing = g?.ID || "";
  $("heading").textContent = g ? "Editar jogo" : "Adicionar jogo";
  $("form").reset();
  $("profile").value = key;
  suggestions(true);
  if (g)
    for (const f of ["Name", "Store", "Folder", "Title", "Exe"])
      $(f.toLowerCase()).value = g[f];
  $("editor").showModal();
}
function fileRows(list) {
  return list
    .map(
      (f) =>
        '<div class="file"><span>' +
        escapeHTML(f.Name) +
        "</span><small>" +
        size(f.Size) +
        "</small></div>",
    )
    .join("");
}
async function show(id) {
  const stamp = ++revision;
  active = id;
  renderList();
  report = null;
  const box = $("details"),
    g = selected();
  const matches = address ? '<div id="matches"></div>' : "";
  if (!g) {
    const t = template(id.slice(prefix.length));
    box.innerHTML =
      '<div class="hero"><small>PERFIL DISPONÍVEL</small><h2>' +
      t.Name +
      "</h2><p>" +
      mappingInfo(t.Key) +
      '</p><button id="setup" class="primary">Configurar jogo</button></div>' +
      matches +
      "<div><h3>Pastas detectadas no PC</h3>" +
      (candidates(t) ||
        "<p>Nenhuma pasta localizada automaticamente. Escolha a pasta de saves ao configurar o jogo.</p>") +
      "</div>";
    $("setup").onclick = () => editor(t.Key);
    renderMatches();
    return;
  }
  box.textContent = "Lendo arquivos…";
  const result = await api("inspect");
  if (stamp !== revision) return;
  report = result;
  const { pc, history, issue, slots } = report;
  box.innerHTML =
    '<div class="row"><div><h2>' +
    escapeHTML(g.Name) +
    '</h2><span class="tag">' +
    escapeHTML(g.Store) +
    '</span></div><div><button id="edit">Editar</button> <button class="quiet" id="remove">Remover</button></div></div>' +
    matches +
    "<div><h3>Arquivos do PC</h3><p>" +
    escapeHTML(g.Folder) +
    "</p>" +
    (issue
      ? '<p class="note">' + escapeHTML(issue) + "</p>"
      : '<br><div class="metrics"><div><p>Última alteração</p><b>' +
        date(pc.Changed) +
        "</b></div><div><p>" +
        pc.Files.length +
        " arquivos</p><b>" +
        size(pc.Size) +
        "</b></div></div><details><summary>Ver arquivos</summary>" +
        fileRows(pc.Files) +
        "</details>") +
    "</div>" +
    '<div id="transfer"></div><div><div class="row"><h3>Backups e exportações</h3><button id="backup" ' +
    (issue ? "disabled" : "") +
    ">Criar backup</button></div>" +
    ((history || [])
      .map(
        (f) =>
          '<div class="file"><span>' +
          escapeHTML(f.Name) +
          "<p>" +
          size(f.Size) +
          '</p></span><a href="/zip/' +
          g.ID +
          "/" +
          encodeURIComponent(f.Name) +
          '" download>Baixar</a></div>',
      )
      .join("") || "<p>Nenhum ZIP criado para este jogo.</p>") +
    "</div>";
  $("edit").onclick = () => editor(g.Profile, g);
  $("remove").onclick = () => {
    if (
      confirm(
        "Remover apenas o cadastro? Os arquivos e backups permanecerão no disco.",
      )
    )
      run(async () => {
        await api("remove");
        await refresh();
      });
  };
  $("backup").onclick = (e) =>
    run(async () => {
      await api("backup");
      notify("Backup verificado e salvo.");
      if (active === id) await show(id);
    }, e.target);
  const dest = $("transfer");
  dest.innerHTML =
    "<h3>Transferência com PS5</h3><p>" + mappingInfo(g.Profile) + "</p>";
  if (!slots?.length) {
    if (["crimson", "control", "phantom"].includes(g.Profile))
      dest.innerHTML +=
        '<p class="note">Nenhum slot reconhecido nesta pasta.</p>';
    return renderMatches();
  }
  dest.innerHTML +=
    '<label>Slot no PC<select id="slot">' +
    slots
      .map((v) =>
        option(v.Name, v.Name + " · " + date(v.Changed) + " · " + size(v.Size)),
      )
      .join("") +
    "</select></label>";
  if (!address) {
    dest.innerHTML +=
      '<button id="connect" class="wide">Conectar ao Garlic</button>';
    $("connect").onclick = openNetwork;
    return;
  }
  dest.innerHTML +=
    '<label>Destino no PS5<select id="remote"></select></label><div class="row end"><button id="export">PS5 → ZIP do PC</button><button id="preview" class="primary">Comparar e enviar →</button></div>';
  renderMatches();
  for (const op of ["export", "preview"])
    $(op).onclick = (e) => run(() => compare(op, g), e.target);
}
async function compare(op, g) {
  const v = remote[$("remote").value];
  if (!v) throw Error("Selecione um save do PS5.");
  const Target = {
    URL: address,
    Title: v.title_id,
    UID: String(v.uid),
    Save: v.save_name,
    Slot: $("slot").value,
  };
  const p = await api(op, { Target });
  if (active !== g.ID) return;
  if (op === "export") {
    notify("ZIP criado. Nenhum arquivo do PC foi substituído.");
    return show(g.ID);
  }
  $("summary").innerHTML =
    "<h2>PC → PS5</h2><p>" +
    escapeHTML(
      [
        g.Name,
        Target.Slot,
        Target.Title,
        Target.Save,
        ownerLabel(Target.UID),
      ].join(" · "),
    ) +
    "</p>" +
    p.Pairs.map(
      (m) =>
        '<div class="file"><span>' +
        escapeHTML(m.PC) +
        " → " +
        escapeHTML(m.PS5) +
        "</span><small>" +
        (m.Same
          ? "Idêntico"
          : "PC " + size(m.Local) + " · PS5 " + size(m.Remote)) +
        "</small></div>",
    ).join("") +
    (p.Token
      ? '<p class="note">O envio vai substituir os arquivos diferentes no PS5. Feche o jogo nos dois aparelhos. Faça um backup completo no Garlic. O app guarda os arquivos envolvidos, mas versões incompatíveis podem impedir o carregamento.</p>'
      : "<p>Todos os arquivos já são idênticos.</p>");
  $("apply").hidden = !p.Token;
  $("apply").onclick = (e) =>
    run(async () => {
      await api("apply", { Game: g, Target, Token: p.Token });
      $("review").close();
      notify("Arquivos enviados e relidos. Confira o progresso no PS5.");
      await show(g.ID);
    }, e.target);
  $("review").showModal();
}
async function browse(pc_dir) {
  const data = await post({ pc_dir }, "/api/pc-saves");
  $("dirs").innerHTML =
    "<p>" +
    escapeHTML(data.dir) +
    '</p><button id="use" class="primary">Usar esta pasta</button><button id="parent">↑ Pasta acima</button>' +
    data.entries
      .filter((d) => d.is_dir)
      .map(
        (d) =>
          '<button data-dir="' +
          escapeHTML(d.path) +
          '">' +
          escapeHTML(d.name) +
          "</button>",
      )
      .join("");
  $("parent").onclick = () => run(() => browse(data.parent));
  $("use").onclick = () => {
    $("folder").value = data.dir;
    $("picker").close();
  };
  if (!$("picker").open) $("picker").showModal();
}
function openNetwork() {
  $("url").value =
    address || localStorage.getItem("garlic") || lib?.garlic || "";
  $("console").showModal();
}
function renderOwners(oldOwner) {
  const counts = new Map();
  for (const save of [...remote, ...extra]) {
    if (save.source !== $("psSource").value) continue;
    const id = String(save.uid);
    counts.set(id, (counts.get(id) || 0) + 1);
  }
  $("owner").innerHTML =
    option("", "Todos os usuários (" + owners.size + ")") +
    [...owners.keys()]
      .map((uid) =>
        option(uid, ownerLabel(uid) + " · " + countText(counts.get(uid) || 0)),
      )
      .join("");
  if (owners.has(oldOwner)) $("owner").value = oldOwner;
}
function connection(url, data = {}) {
  const oldOwner = url === address ? $("owner").value : "";
  const oldSource = url === address ? $("psSource").value : "ps5";
  if (url !== address) $("searchPS5").value = "";
  address = url;
  remote = data.saves || [];
  extra = data.extra || [];
  owners = new Map((data.users || []).map((u) => [String(u.id), u.name]));
  const sources = {
    ps5: "PS5 interno",
    ps4: "PS4 interno",
    backup: "Backups",
    usb: "USB",
  };
  $("psSource").innerHTML = Object.entries(sources)
    .map(([key, label]) =>
      option(
        key,
        label +
          " (" +
          (key === "ps5"
            ? remote.length
            : extra.filter((v) => v.source === key).length) +
          ")",
      ),
    )
    .join("");
  $("psSource").value = oldSource;
  renderOwners(oldOwner);
  $("userWarning").textContent = data.warning || "";
  $("userWarning").hidden = !data.warning;
  $("ps5").hidden = !address;
  expandPS5(true);
  renderPS5();
  $("console").close();
  $("status").textContent = address
    ? "PS5 conectado · " + countText(remote.length)
    : "Conectar PS5";
  document.querySelector("#network i").classList.toggle("on", !!address);
  return show(active);
}
let requestID = 0;
async function connect(URL) {
  const stamp = ++requestID;
  const result = await api("connect", { Target: { URL } });
  if (stamp !== requestID) return;
  localStorage.setItem("garlic", URL);
  await connection(URL, result);
}
$("network").onclick = openNetwork;
$("disconnect").onclick = () => {
  requestID++;
  return run(() => connection(""));
};
$("reloadPS5").onclick = (e) => run(() => connect(address), e.currentTarget);
$("link").onsubmit = (e) => {
  e.preventDefault();
  const URL = $("url").value.trim();
  run(() => connect(URL), e.submitter);
};
$("add").onclick = () => editor("custom");
$("profile").onchange = () => suggestions(true);
$("filter").oninput = renderList;
$("browse").onclick = () => run(() => browse($("folder").value || lib.home));
$("form").onsubmit = (e) => {
  e.preventDefault();
  const Game = { ID: editing };
  for (const f of ["Profile", "Name", "Store", "Folder", "Title", "Exe"])
    Game[f] = $(f.toLowerCase()).value.trim();
  run(async () => {
    const { id } = await api("save", { Game });
    $("editor").close();
    $("filter").value = "";
    await refresh(id);
  }, e.submitter);
};
document.addEventListener("click", (e) => {
  const b = e.target.closest("button");
  if (!b) return;
  const d = b.dataset;
  if ("close" in d) b.closest("dialog").close();
  if (d.game) run(() => show(d.game));
  if (d.dir) run(() => browse(d.dir));
  if ("path" in d) {
    if (!$("editor").open) editor(active.slice(prefix.length));
    choose(d.path);
  }
});
for (const d of document.querySelectorAll("dialog"))
  d.addEventListener("close", () => message(""));
run(async () => {
  await refresh();
  if (lib.garlic && !requestID) await connect(lib.garlic);
});
