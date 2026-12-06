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
