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
