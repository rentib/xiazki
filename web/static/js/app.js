// Small client-side helpers; no inline scripts so the CSP can stay strict.
(() => {
  const closeModal = () => {
    stopScanner();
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

  // ISBN scanner (autofill modal): reads a book's EAN-13 barcode with the
  // browser's BarcodeDetector; the button stays hidden where it's missing.
  const scanSupported =
    "BarcodeDetector" in window
      ? BarcodeDetector.getSupportedFormats()
          .then((f) => f.includes("ean_13"))
          .catch(() => false)
      : Promise.resolve(false);
  let scan = null; // {stream, timer, panel} while the camera is on

  function stopScanner() {
    if (!scan) return;
    scan.stream.getTracks().forEach((t) => t.stop());
    clearInterval(scan.timer);
    scan.panel.classList.add("hidden");
    scan = null;
  }

  document.addEventListener("htmx:load", async (e) => {
    const btns = e.detail.elt.querySelectorAll("[data-scan-isbn]");
    if (btns.length && (await scanSupported))
      btns.forEach((b) => b.classList.remove("hidden"));
  });
  document.addEventListener("htmx:beforeSwap", (e) => {
    if (e.detail.target?.id === "modal") stopScanner();
  });

  document.addEventListener("click", async (e) => {
    if (e.target.closest("[data-scan-cancel]")) return stopScanner();
    const btn = e.target.closest("[data-scan-isbn]");
    if (!btn || scan) return;
    const form = btn.closest("form");
    const panel = form.querySelector("[data-scanner]");
    const video = panel.querySelector("video");
    let stream;
    try {
      stream = await navigator.mediaDevices.getUserMedia({
        video: { facingMode: "environment" },
      });
    } catch (err) {
      return toast("Camera unavailable: " + err.message);
    }
    video.srcObject = stream;
    await video.play().catch(() => {});
    panel.classList.remove("hidden");
    const detector = new BarcodeDetector({ formats: ["ean_13"] });
    let busy = false;
    const timer = setInterval(async () => {
      if (busy || !scan || video.readyState < 2) return;
      busy = true;
      try {
        const codes = await detector.detect(video);
        // Bookland EAN (978/979) is the ISBN-13; skips price/store codes.
        const isbn = codes
          .map((c) => c.rawValue)
          .find((v) => /^97[89]\d{10}$/.test(v));
        if (isbn && scan) {
          stopScanner();
          const field = form.elements.isbn;
          field.value = isbn;
          field.focus();
        }
      } catch {
        // a frame that can't be read; try the next one
      } finally {
        busy = false;
      }
    }, 200);
    scan = { stream, timer, panel };
  });
})();
