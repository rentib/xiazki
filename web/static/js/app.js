// Small client-side helpers; no inline scripts so the CSP can stay strict.
(() => {
  const closeModal = () => {
    const m = document.getElementById("modal");
    if (m) m.innerHTML = "";
  };

  // Toasts: errors from htmx requests and {"toast": "..."} via HX-Trigger.
  const toast = (msg, kind = "error") => {
    const box = document.getElementById("toasts");
    if (!box || !msg) return;
    const el = document.createElement("div");
    el.className =
      "rounded-md px-4 py-2 text-sm shadow-lg text-background " +
      (kind === "ok" ? "bg-green" : "bg-red");
    el.textContent = msg;
    box.appendChild(el);
    setTimeout(() => el.remove(), 5000);
  };

  document.addEventListener("htmx:responseError", (e) => {
    const xhr = e.detail.xhr;
    if (xhr.getResponseHeader("HX-Redirect")) return; // e.g. session expired
    toast(xhr.responseText || xhr.statusText || "Request failed");
  });
  document.addEventListener("htmx:sendError", () => toast("Network error"));
  document.addEventListener("toast", (e) => toast(e.detail.value, "ok"));

  // Modals: click on the backdrop, [data-close-modal], or Escape.
  // [data-toggle=id] toggles an element; clicking elsewhere hides it again.
  document.addEventListener("click", (e) => {
    if (
      e.target.matches("[data-modal-backdrop]") ||
      e.target.closest("[data-close-modal]")
    ) {
      closeModal();
    }
    const toggle = e.target.closest("[data-toggle]");
    document.querySelectorAll("[data-toggled]").forEach((el) => {
      if (!toggle || el.id !== toggle.dataset.toggle)
        el.classList.add("hidden");
    });
    if (toggle) {
      const el = document.getElementById(toggle.dataset.toggle);
      el.classList.toggle("hidden");
      el.dataset.toggled = "";
    }
  });
  document.addEventListener("keydown", (e) => {
    if (e.key !== "Escape") return;
    const open = document.querySelector("[data-toggled]:not(.hidden)");
    if (open) return open.classList.add("hidden");
    closeModal();
  });

  // Dropdowns (components.Dropdown): picking an option sets the hidden
  // input and fires "change" on it; the click handler above closes the list.
  document.addEventListener("click", (e) => {
    const opt = e.target.closest("[data-dropdown] [data-value]");
    if (!opt) return;
    const box = opt.closest("[data-dropdown]");
    const input = box.querySelector("input[type=hidden]");
    box.querySelector("[data-dropdown-label]").textContent = opt.textContent
      .trim()
      .replace(/✓$/, "")
      .trim();
    box
      .querySelectorAll("[data-value]")
      .forEach((o) => o.setAttribute("aria-selected", o === opt));
    box.querySelector("[data-toggle]").focus();
    if (input.value === opt.dataset.value) return;
    input.value = opt.dataset.value;
    input.dispatchEvent(new Event("change", { bubbles: true }));
  });

  // Autofill: copy a chosen match's values into the book form. Capture phase
  // so it runs before htmx (match forms also opt out of hx-boost).
  document.addEventListener(
    "submit",
    (e) => {
      const match = e.target.closest("[data-autofill]");
      if (!match) return;
      e.preventDefault();
      e.stopPropagation();
      const form = document.getElementById("book-form");
      if (!form) return;
      for (const [name, value] of new FormData(match)) {
        const field = form.elements[name];
        if (field && value) field.value = value;
      }
      closeModal();
    },
    true,
  );
})();
