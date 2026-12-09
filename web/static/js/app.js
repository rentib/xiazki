// Small client-side helpers; no inline scripts so the CSP can stay strict.
(() => {
  // Fires "modal:close" so others (the ISBN scanner) can clean up.
  const closeModal = () => {
    document.dispatchEvent(new Event("modal:close"));
    const m = document.getElementById("modal");
    if (m) m.innerHTML = "";
  };

  // Toasts: errors from htmx requests, {"toast": "..."} via HX-Trigger, and
  // "toast" events from our own scripts ({value, kind}).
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
  document.addEventListener("toast", (e) =>
    toast(e.detail.value, e.detail.kind ?? "ok"),
  );

  // htmx focuses a swapped-in [autofocus] field with the caret at the start;
  // move it to the end so the value can be extended or trimmed.
  document.addEventListener("htmx:afterSettle", (e) => {
    const input = e.detail.elt.querySelector('input[type="text"][autofocus]');
    if (input) input.setSelectionRange(input.value.length, input.value.length);
  });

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

  // Charts (go-echarts, width 100%) follow their container on resize/rotate.
  window.addEventListener("resize", () => {
    document
      .querySelectorAll("[_echarts_instance_]")
      .forEach((el) => window.echarts?.getInstanceByDom(el)?.resize());
  });

  // input[type=file][data-file-name=id] shows the chosen file's name in #id.
  document.addEventListener("change", (e) => {
    const input = e.target.closest("input[type=file][data-file-name]");
    if (!input) return;
    const out = document.getElementById(input.dataset.fileName);
    if (!out) return;
    const name = input.files[0]?.name;
    // data-file-empty: text to show with no file (default: nothing).
    out.textContent = name
      ? (out.dataset.filePrefix ?? "Upload: ") + name
      : (out.dataset.fileEmpty ?? "");
  });

  // Dropdowns (components.Dropdown): picking an option sets the hidden
  // input and fires "change" on it; the click handler above closes the list.
  document.addEventListener("click", (e) => {
    const opt = e.target.closest("[data-dropdown] [data-value]");
    if (!opt) return;
    const box = opt.closest("[data-dropdown]");
    const input = box.querySelector("input[type=hidden]");
    box.querySelector("[data-dropdown-label]").textContent = opt.querySelector(
      "[data-option-label]",
    ).textContent;
    box
      .querySelectorAll("[data-value]")
      .forEach((o) => o.setAttribute("aria-selected", o === opt));
    box.querySelector("[data-toggle]").focus();
    if (input.value === opt.dataset.value) return;
    input.value = opt.dataset.value;
    input.dispatchEvent(new Event("change", { bubbles: true }));
  });

  // Name suggestions under [data-suggest] fields (lists from /suggest/:field).
  // A [data-multi] field holds a comma separated list: picking completes its
  // last name. Options never take focus, so the input keeps it.
  const suggestions = (box) => box.querySelector("[role=listbox]");
  const pickSuggestion = (opt) => {
    const box = opt.closest("[data-suggest]");
    const input = box.querySelector("input");
    const name = opt.dataset.suggestion;
    if (input.hasAttribute("data-multi")) {
      const i = input.value.lastIndexOf(",");
      input.value =
        (i < 0 ? "" : input.value.slice(0, i + 1) + " ") + name + ", ";
    } else {
      input.value = name;
    }
    suggestions(box)?.remove();
    input.focus();
  };
  document.addEventListener("mousedown", (e) => {
    if (e.target.closest("[data-suggestion]")) e.preventDefault();
  });
  document.addEventListener("click", (e) => {
    const opt = e.target.closest("[data-suggestion]");
    if (opt) pickSuggestion(opt);
  });
  // Capture phase, so Escape closes the list before it reaches the modal handler.
  document.addEventListener(
    "keydown",
    (e) => {
      const box = e.target.closest?.("[data-suggest]");
      const list = box && suggestions(box);
      if (!list) return;
      const opts = [...list.querySelectorAll("[data-suggestion]")];
      const cur = opts.findIndex(
        (o) => o.getAttribute("aria-selected") === "true",
      );
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        const n =
          e.key === "ArrowDown"
            ? (cur + 1) % opts.length
            : (cur <= 0 ? opts.length : cur) - 1;
        opts.forEach((o, i) => o.setAttribute("aria-selected", i === n));
        opts[n].scrollIntoView({ block: "nearest" });
      } else if (e.key === "Enter" && cur >= 0) {
        e.preventDefault();
        pickSuggestion(opts[cur]);
      } else if (e.key === "Escape") {
        e.stopPropagation();
        list.remove();
      }
    },
    true,
  );
  document.addEventListener("focusout", (e) => {
    const box = e.target.closest?.("[data-suggest]");
    if (box && !box.contains(e.relatedTarget)) suggestions(box)?.remove();
  });
  // A list that arrives after the field lost focus is dropped.
  document.addEventListener("htmx:beforeSwap", (e) => {
    const box = e.detail.target.closest?.("[data-suggest]");
    if (box && !box.contains(document.activeElement))
      e.detail.shouldSwap = false;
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
