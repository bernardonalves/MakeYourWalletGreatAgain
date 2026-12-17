if ("serviceWorker" in navigator) {
  navigator.serviceWorker.register("/sw.js");
}

// Plain (non-htmx) forms: data-confirm asks first, and submit buttons are disabled
// after the first press. htmx forms use hx-confirm and hx-disable instead.
document.addEventListener("submit", (e) => {
  const form = e.target;
  if (form.hasAttribute("hx-post")) return;
  if (form.dataset.confirm && !confirm(form.dataset.confirm)) {
    e.preventDefault();
    return;
  }
  setTimeout(() => {
    form.querySelectorAll("button[type=submit], button:not([type])").forEach((b) => (b.disabled = true));
  });
});

// Toggles (theme, privacy, the account page's cards panel): switch the class on
// <html> right away, then let the server store the choice in a cookie so the next
// page renders the same way.
document.addEventListener("click", (e) => {
  const button = e.target.closest("[data-toggle]");
  if (!button) return;
  const root = document.documentElement;
  const body = new URLSearchParams();
  const name = button.dataset.toggle;
  if (name === "theme") {
    const dark = root.classList.contains("dark") ||
      (!root.classList.contains("light") && matchMedia("(prefers-color-scheme: dark)").matches);
    const next = dark ? "light" : "dark";
    root.classList.remove("light", "dark");
    root.classList.add(next);
    body.set("theme", next);
  } else {
    const cls = name === "cards" ? "cards-open" : "privacy";
    body.set(name, root.classList.toggle(cls) ? "1" : "0");
  }
  fetch("/preferences", { method: "POST", body });
});

// data-show buttons show or hide an element by id; a shown form gets its amount focused.
document.addEventListener("click", (e) => {
  const button = e.target.closest("[data-show]");
  if (!button) return;
  const target = document.getElementById(button.dataset.show);
  target.hidden = !target.hidden;
  if (!target.hidden) target.querySelector("input[name=amount]")?.focus();
});

// Modals: data-dialog buttons open a <dialog>, a click on its backdrop closes it, and
// a dialog rendered with data-open (after a settings error) opens by itself.
document.addEventListener("click", (e) => {
  const button = e.target.closest("[data-dialog]");
  if (button) document.getElementById(button.dataset.dialog).showModal();
  if (e.target.tagName === "DIALOG") e.target.close();
});
function openDialogs() {
  document.querySelectorAll("dialog[data-open]:not([open])").forEach((d) => d.showModal());
}
document.addEventListener("DOMContentLoaded", openDialogs);
document.addEventListener("htmx:after:swap", openDialogs);

// Payee pickers ([data-picker]): the list opens on focus with every option, narrows
// to the options containing the typed text, and a click, a tap, or Enter on an
// option highlighted with the arrow keys fills the input. A name that isn't listed
// is typed in as usual and becomes a new payee. The input's aria-controls names the
// list; a list shared by several pickers moves under the one being opened, and
// data-exclude leaves one option out (the payee being merged).
function picker(el) {
  const box = el.closest?.("[data-picker]");
  if (!box) return null;
  const input = box.querySelector("input");
  return { box, input, list: document.getElementById(input.getAttribute("aria-controls")) };
}
function openPicker(p, query) {
  if (p.list.parentElement !== p.box) p.box.append(p.list);
  const q = query.trim().toLowerCase();
  const skip = (p.input.dataset.exclude || "").toLowerCase();
  let heading = null;
  let any = false;
  for (const li of p.list.children) {
    if (li.getAttribute("role") !== "option") {
      heading = li;
      heading.hidden = true;
      continue;
    }
    const value = li.dataset.value.toLowerCase();
    li.hidden = !value.includes(q) || value === skip;
    li.removeAttribute("aria-selected");
    if (!li.hidden) {
      any = true;
      if (heading) heading.hidden = false;
    }
  }
  p.list.hidden = !any;
  p.input.setAttribute("aria-expanded", String(any));
  p.input.removeAttribute("aria-activedescendant");
}
function closePicker(p) {
  p.list.hidden = true;
  p.input.setAttribute("aria-expanded", "false");
  p.input.removeAttribute("aria-activedescendant");
}
function highlight(p, step) {
  const options = [...p.list.querySelectorAll("[role=option]:not([hidden])")];
  if (!options.length) return;
  const current = options.findIndex((li) => li.getAttribute("aria-selected") === "true");
  const next = current < 0 ? (step > 0 ? 0 : options.length - 1) : (current + step + options.length) % options.length;
  options[current]?.removeAttribute("aria-selected");
  options[next].setAttribute("aria-selected", "true");
  options[next].id ||= `${p.list.id}-${[...p.list.children].indexOf(options[next])}`;
  p.input.setAttribute("aria-activedescendant", options[next].id);
  options[next].scrollIntoView({ block: "nearest" });
}
document.addEventListener("focusin", (e) => {
  const p = picker(e.target);
  if (p && e.target === p.input) openPicker(p, "");
});
document.addEventListener("input", (e) => {
  const p = picker(e.target);
  if (p && e.target === p.input) openPicker(p, p.input.value);
});
document.addEventListener("focusout", (e) => {
  const p = picker(e.target);
  if (!p || e.target !== p.input) return;
  // On touch screens a tap on an option can blur the input before its click arrives.
  setTimeout(() => document.activeElement !== p.input && closePicker(p), 200);
});
document.addEventListener("mousedown", (e) => {
  if (e.target.closest("[data-picker] [role=listbox]")) e.preventDefault(); // keeps the focus in the input
});
document.addEventListener("click", (e) => {
  const option = e.target.closest("[data-picker] [role=option]");
  const p = picker(e.target);
  if (option) {
    p.input.value = option.dataset.value;
    closePicker(p);
  } else if (p && e.target === p.input && p.list.hidden) {
    openPicker(p, "");
  }
});
document.addEventListener("keydown", (e) => {
  const p = picker(e.target);
  if (!p || e.target !== p.input) return;
  if (e.key === "ArrowDown" || e.key === "ArrowUp") {
    e.preventDefault();
    if (p.list.hidden) openPicker(p, p.input.value);
    highlight(p, e.key === "ArrowDown" ? 1 : -1);
  } else if (e.key === "Enter" && !p.list.hidden) {
    const option = p.list.querySelector("[aria-selected=true]");
    if (!option) return;
    e.preventDefault(); // picks the payee instead of saving the form
    p.input.value = option.dataset.value;
    closePicker(p);
  } else if (e.key === "Escape" && !p.list.hidden) {
    e.preventDefault();
    closePicker(p);
  }
});

// data-copy buttons copy the text of the element they name (a new API token), and say
// so. Without the Clipboard API (plain http) the text is still there to select.
document.addEventListener("click", async (e) => {
  const button = e.target.closest("[data-copy]");
  if (!button) return;
  try {
    await navigator.clipboard.writeText(document.getElementById(button.dataset.copy).textContent);
    button.textContent = "Copied";
  } catch {
    button.textContent = "Select it to copy";
  }
});

// Filter lists ([data-dropdown] <details>) close on a click outside them, which also
// closes one when another opens, and on Escape.
document.addEventListener("click", (e) => {
  document.querySelectorAll("details[data-dropdown][open]").forEach((d) => {
    if (!d.contains(e.target)) d.open = false;
  });
});
document.addEventListener("keydown", (e) => {
  if (e.key !== "Escape") return;
  document.querySelectorAll("details[data-dropdown][open]").forEach((d) => (d.open = false));
});

// Copy categories ([data-copy-tree]): All ticks every category, a group ticks its
// categories, and each category keeps its group and All in step. Only the category
// boxes are sent.
document.addEventListener("change", (e) => {
  const tree = e.target.closest("[data-copy-tree]");
  if (!tree) return;
  const cats = [...tree.querySelectorAll("input[name=category]")];
  if (e.target.matches("[data-check-all]")) {
    cats.forEach((c) => (c.checked = e.target.checked));
  } else if (e.target.dataset.checkGroup) {
    cats.filter((c) => c.dataset.group === e.target.dataset.checkGroup).forEach((c) => (c.checked = e.target.checked));
  }
  tree.querySelectorAll("[data-check-group]").forEach((g) => {
    const mine = cats.filter((c) => c.dataset.group === g.dataset.checkGroup);
    g.checked = mine.length > 0 && mine.every((c) => c.checked);
  });
  tree.querySelector("[data-check-all]").checked = cats.length > 0 && cats.every((c) => c.checked);
});
