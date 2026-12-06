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

// Sidebar toggles: switch the class on <html> right away, then let the server
// store the choice in a cookie so the next page renders the same way.
document.addEventListener("click", (e) => {
  const button = e.target.closest("[data-toggle]");
  if (!button) return;
  const root = document.documentElement;
  const body = new URLSearchParams();
  if (button.dataset.toggle === "theme") {
    const dark = root.classList.contains("dark") ||
      (!root.classList.contains("light") && matchMedia("(prefers-color-scheme: dark)").matches);
    const next = dark ? "light" : "dark";
    root.classList.remove("light", "dark");
    root.classList.add(next);
    body.set("theme", next);
  } else {
    body.set("privacy", root.classList.toggle("privacy") ? "1" : "0");
  }
  fetch("/preferences", { method: "POST", body });
});
