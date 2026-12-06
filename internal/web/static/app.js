if ("serviceWorker" in navigator) {
  navigator.serviceWorker.register("/sw.js");
}

// Forms with data-confirm ask first; every submit button is disabled after the
// first press. The server also ignores a repeated create (same transaction id).
document.addEventListener("submit", (e) => {
  const form = e.target;
  if (form.dataset.confirm && !confirm(form.dataset.confirm)) {
    e.preventDefault();
    return;
  }
  setTimeout(() => {
    form.querySelectorAll("button[type=submit], button:not([type])").forEach((b) => (b.disabled = true));
  });
});
