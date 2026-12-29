interface Summary {
  id: string;
  title: string;
  format: string;
  updated: number;
  shared: boolean;
}

interface Share {
  id: string;
  live: boolean;
  locked: boolean;
  views: number;
  expires: number | null;
  cap: number | null;
}

interface Preview {
  title: string;
  html: string;
}

interface Detail extends Preview {
  id: string;
  base: string;
  version: string;
}

type Selectors = {
  "#brand": HTMLTemplateElement;
  "#search": HTMLInputElement;
  "#card": HTMLTemplateElement;
  "#sort": HTMLSelectElement;
  "#links input": HTMLInputElement;
};

const $ = <K extends string>(s: K) =>
  document.querySelector(s) as K extends keyof Selectors
    ? Selectors[K]
    : K extends keyof HTMLElementTagNameMap
      ? HTMLElementTagNameMap[K]
      : HTMLElement;

const guest = location.pathname === "/s";
const dialog = $("dialog");

for (const header of document.querySelectorAll("main header"))
  header.prepend($("#brand").content.cloneNode(true));

function show(id: string) {
  for (const main of document.querySelectorAll("main")) main.hidden = main.id !== id;
}

class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message);
  }
}

async function api<T = unknown>(path: string, data?: unknown, method = data ? "POST" : "GET") {
  const res = await fetch(path, {
    method,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
  const result = await res.json();
  if (!res.ok) {
    if (res.status === 401 && !guest) {
      dialog.close();
      document.title = "Sign in · Folio";
      show("gate");
    }
    throw new ApiError(result.error, res.status);
  }
  return result as T;
}

function element<K extends keyof HTMLElementTagNameMap>(tag: K, text: string) {
  const e = document.createElement(tag);
  e.textContent = text;
  return e;
}

const date = (n: number) =>
  new Date(n).toLocaleString(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  });

function read(item: Preview) {
  document.title = item.title + " · Folio";
  $("#title").textContent = item.title;
  document.querySelector<HTMLIFrameElement>("#reader iframe")!.srcdoc = item.html;
  show("reader");
}

let current: Detail, items: Summary[];
let filter = "all";

const previews = new IntersectionObserver(
  (entries) => {
    for (const entry of entries) {
      if (!entry.isIntersecting) continue;
      previews.unobserve(entry.target);
      const frame = entry.target as HTMLIFrameElement;
      api<Preview>("/artifact/" + frame.dataset.id)
        .then((item) => {
          if (frame.isConnected) frame.srcdoc = item.html;
        })
        .catch(() => {
          if (frame.isConnected) frame.replaceWith(element("p", "Preview unavailable"));
        });
    }
  },
  { rootMargin: "160px" },
);

function relative(updated: number) {
  const minutes = Math.floor((Date.now() - updated) / 60000);
  if (minutes < 1) return "Just now";
  if (minutes < 60) return minutes + " min ago";
  if (minutes < 1440) return Math.floor(minutes / 60) + " hr ago";
  if (minutes < 2880) return "Yesterday";
  return new Date(updated).toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
  });
}

function render() {
  const rows = $("#rows");
  previews.disconnect();
  rows.replaceChildren();
  $("#empty").hidden = items.length > 0;

  const query = $("#search").value.trim().toLowerCase();
  const visible = items.filter(
    (item) =>
      (filter === "all" || filter === item.format || (filter === "shared" && item.shared)) &&
      item.title.toLowerCase().includes(query),
  );
  if ($("#sort").value === "oldest") visible.reverse();
  if ($("#sort").value === "title") visible.sort((a, b) => a.title.localeCompare(b.title));

  for (const item of visible) {
    const card = $("#card").content.firstElementChild!.cloneNode(true) as HTMLAnchorElement;
    card.href = "#" + item.id;
    card.querySelector("strong")!.textContent = item.title;
    card.querySelector("small")!.textContent =
      (item.format === "html" ? "HTML" : "Markdown") + " · " + relative(item.updated);
    card.title = item.title + " · " + date(item.updated);
    if (!item.shared) card.querySelector(".shared")!.remove();
    const frame = card.querySelector("iframe")!;
    frame.dataset.id = item.id;
    rows.append(card);
    previews.observe(frame);
  }

  if (!visible.length && items.length)
    rows.append(element("p", "No artifacts match these filters."));
}

for (const button of document.querySelectorAll<HTMLButtonElement>("#filters button")) {
  button.onclick = () => {
    $("#filters [aria-pressed=true]").setAttribute("aria-pressed", "false");
    button.setAttribute("aria-pressed", "true");
    filter = button.dataset.filter!;
    render();
  };
}

$("#sort").onchange = render;

document.addEventListener("keydown", (event) => {
  if (
    event.key === "/" &&
    !$("#library").hidden &&
    document.activeElement !== $("#search") &&
    !event.metaKey &&
    !event.ctrlKey
  ) {
    event.preventDefault();
    $("#search").focus();
  }
});

async function load() {
  $("#error").textContent = "";
  const id = location.hash.slice(1);
  if (guest) {
    $(".intro").hidden = true;
    $("#login h1").textContent = "Shared artifact";
    $("#passlabel").firstChild!.textContent = "Guest password";
    $("#login button").textContent = "Open artifact";
    for (const el of document.querySelectorAll<HTMLElement>("nav a,nav button")) el.hidden = true;
    if (!id) {
      $("#passlabel").hidden = true;
      $("#login button").hidden = true;
      $("#login p").textContent = "This link has expired or been revoked.";
      show("gate");
      return;
    }
    try {
      read(await api<Preview>("/open", { id, password: "" }));
    } catch (err) {
      show("gate");
      if (err instanceof ApiError && err.status === 401) {
        $("#login input").focus();
      } else {
        if (err instanceof ApiError && err.status === 410) {
          $("#passlabel").hidden = true;
          $("#login button").hidden = true;
        }
        $("#login p").textContent = err instanceof Error ? err.message : "Request failed.";
      }
    }
    return;
  }

  if (id) {
    current = await api<Detail>("/artifact/" + encodeURIComponent(id));
    current.id = id;
    read(current);
  } else {
    items = await api<Summary[]>("/library");
    document.title = "Artifacts · Folio";
    document.querySelector<HTMLIFrameElement>("#reader iframe")!.removeAttribute("srcdoc");
    render();
    show("library");
  }
}

function links(shares: Share[]) {
  const list = $("#links");
  list.replaceChildren();
  for (const link of shares) {
    const expired =
      (link.expires && link.expires <= Date.now()) || (link.cap && link.views >= link.cap);
    const details = [
      link.live ? "Live" : "Frozen",
      link.locked ? "Password required" : "",
      link.views + (link.cap ? " of " + link.cap : "") + " views",
      expired ? "Expired" : link.expires ? "Until " + date(link.expires) : "No deadline",
    ]
      .filter(Boolean)
      .join(" · ");

    const actions = element("div", ""),
      input = element("input", ""),
      copy = element("button", "Copy"),
      revoke = element("button", "Revoke");
    actions.className = "actions";
    input.readOnly = true;
    input.value = current.base + "/s#" + link.id;
    input.setAttribute("aria-label", "Guest URL");
    input.onclick = () => input.select();

    copy.onclick = async () => {
      input.select();
      try {
        await navigator.clipboard.writeText(input.value);
        copy.textContent = "Copied";
      } catch {
        copy.textContent = "Copy manually";
      }
    };

    revoke.onclick = async () => {
      await api("/share/" + link.id, undefined, "DELETE");
      await refresh();
    };

    if (!expired) actions.append(input, copy);
    actions.append(revoke);
    list.append(element("hr", ""), element("small", details), actions);
  }
}

async function refresh() {
  links(await api<Share[]>("/links/" + current.id));
}

$("#share").onclick = async () => {
  await refresh();
  dialog.showModal();
};

$("#close").onclick = () => dialog.close();

$("#remove").onclick = async () => {
  if (confirm("Delete this artifact and revoke every guest link?")) {
    await api("/artifact/" + current.id, undefined, "DELETE");
    location.href = "/";
  }
};

$("#logout").onclick = async () => {
  await api("/logout", {});
  location.href = "/";
};

$("#search").oninput = render;

for (const form of document.forms) {
  form.onsubmit = async (e) => {
    e.preventDefault();
    const data = Object.fromEntries(new FormData(form)),
      button = form.querySelector("button")!,
      alert = form.querySelector("p")!;
    button.disabled = true;
    alert.textContent = "";
    try {
      if (form.id === "create") {
        await api("/share", {
          artifact: current.id,
          version: current.version,
          password: data.password,
          cap: data.cap ? Number(data.cap) : null,
          expires: data.expires ? Date.parse(String(data.expires)) : null,
          live: data.mode === "live",
        });
        form.reset();
        await refresh();
        $("#links input")?.select();
      } else if (guest) {
        read(
          await api<Preview>("/open", {
            id: location.hash.slice(1),
            password: data.password,
          }),
        );
        form.reset();
      } else {
        await api("/login", data);
        form.reset();
        await load();
      }
    } catch (err) {
      alert.textContent = err instanceof Error ? err.message : "Request failed.";
    } finally {
      button.disabled = false;
    }
  };
}

window.onunhandledrejection = (e) => {
  $("#error").textContent = e.reason.message;
};

window.onhashchange = () => location.reload();

load().catch((err) => {
  if ($("#gate").hidden) {
    show("library");
    $("#error").textContent = err.message;
  }
});
