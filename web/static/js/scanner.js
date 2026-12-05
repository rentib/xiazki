// ISBN scanner (autofill modal): reads a book's EAN-13 barcode with the
// browser's BarcodeDetector. Where that's missing (iOS Safari, Firefox) a
// vendored polyfill (ZXing-C++ as wasm) is loaded on the first scan. The
// button needs only a camera API, which browsers expose in secure contexts
// (HTTPS or localhost).
//
// Vendored files, copied unchanged from the npm packages (MIT):
//   vendor/barcode-detector.js  barcode-detector@3.2.5 dist/iife/polyfill.js
//   vendor/zxing_reader.wasm    zxing-wasm@3.1.8 dist/reader/zxing_reader.wasm
// The polyfill embeds the wasm's SHA-256 and the zxing-wasm version it
// expects; upgrade both together.
//
// Talks to app.js only through events: "toast" to show an error, and
// "modal:close" to release the camera.
(() => {
  const toast = (value) =>
    document.dispatchEvent(
      new CustomEvent("toast", { detail: { value, kind: "error" } }),
    );

  const VENDOR = "/static/js/vendor/";
  const nativeScan =
    "BarcodeDetector" in window
      ? BarcodeDetector.getSupportedFormats()
          .then((f) => f.includes("ean_13"))
          .catch(() => false)
      : Promise.resolve(false);
  const scanSupported = nativeScan.then(
    (ok) => ok || !!navigator.mediaDevices?.getUserMedia,
  );

  let detectorReady = null; // memoised: resolves once BarcodeDetector works
  function loadDetector() {
    detectorReady ??= nativeScan
      .then(async (ok) => {
        if (ok) return;
        await new Promise((resolve, reject) => {
          const s = document.createElement("script");
          s.src = VENDOR + "barcode-detector.js";
          s.onload = resolve;
          s.onerror = () => reject(new Error("failed to load"));
          document.head.appendChild(s);
        });
        // Serve the wasm ourselves instead of the polyfill's default CDN.
        BarcodeDetectionAPI.setZXingModuleOverrides({
          locateFile: (path, prefix) =>
            path.endsWith(".wasm")
              ? VENDOR + "zxing_reader.wasm"
              : prefix + path,
        });
        await BarcodeDetectionAPI.prepareZXingModule({ fireImmediately: true });
      })
      .catch((err) => {
        detectorReady = null; // let the next click retry
        throw err;
      });
    return detectorReady;
  }

  let scan = null; // {stream, timer, panel, video} while the camera is on

  function stopScanner() {
    if (!scan) return;
    scan.stream.getTracks().forEach((t) => t.stop());
    clearInterval(scan.timer);
    scan.panel.classList.add("hidden");
    scan.video?.remove();
    scan = null;
  }

  document.addEventListener("htmx:load", async (e) => {
    const btns = e.detail.elt.querySelectorAll("[data-scan-isbn]");
    if (btns.length && (await scanSupported))
      btns.forEach((b) => b.classList.remove("hidden"));
  });
  document.addEventListener("modal:close", stopScanner);
  document.addEventListener("htmx:beforeSwap", (e) => {
    if (e.detail.target?.id === "modal") stopScanner();
  });

  document.addEventListener("click", async (e) => {
    const cancel = e.target.closest("[data-scan-cancel]");
    if (cancel) {
      stopScanner();
      // Also covers Stop pressed during the permission prompt.
      return cancel.closest("[data-scanner]").classList.add("hidden");
    }
    const btn = e.target.closest("[data-scan-isbn]");
    if (!btn || scan) return;
    const form = btn.closest("form");
    const panel = form.querySelector("[data-scanner]");
    if (!panel.classList.contains("hidden")) return; // already starting
    const loading = panel.querySelector("[data-scan-loading]");
    loading.classList.remove("hidden");
    panel.classList.remove("hidden");
    // The polyfill (~1 MB on first use) downloads while the camera starts.
    const ready = loadDetector();
    ready.catch(() => {}); // handled below; avoid an unhandled rejection
    let stream;
    try {
      stream = await navigator.mediaDevices.getUserMedia({
        video: { facingMode: "environment" },
      });
    } catch (err) {
      panel.classList.add("hidden");
      return toast("Camera unavailable: " + err.message);
    }
    // Stopped, or the modal closed, during the permission prompt.
    if (scan || !panel.isConnected || panel.classList.contains("hidden"))
      return stream.getTracks().forEach((t) => t.stop());
    // Hold the camera in `scan` now so closing the modal releases it even
    // while the detector is still loading.
    scan = { stream, timer: null, panel };
    const mine = scan;
    // A fresh <video> per scan: iOS Safari leaves one blank that htmx parsed
    // into the page (and that sat hidden), even while it plays the stream.
    const video = document.createElement("video");
    // Fills the box, cropped (phones give portrait frames).
    video.className = "absolute inset-0 h-full w-full object-cover";
    for (const a of ["autoplay", "muted", "playsinline"]) video.setAttribute(a, "");
    video.muted = true;
    video.addEventListener("loadeddata", () => loading.classList.add("hidden"), {
      once: true,
    });
    panel.querySelector("[data-scan-view]").prepend(video);
    scan.video = video;
    video.srcObject = stream;
    await video.play().catch(() => {});
    try {
      await ready;
    } catch (err) {
      if (scan === mine) stopScanner();
      return toast("Scanner unavailable: " + err.message);
    }
    if (scan !== mine) return; // stopped while loading
    const detector = new BarcodeDetector({ formats: ["ean_13"] });
    // Frames go through our own <canvas> rather than handing the polyfill the
    // video, which it would draw into an OffscreenCanvas.
    const canvas = document.createElement("canvas");
    const ctx = canvas.getContext("2d", { willReadFrequently: true });
    let busy = false;
    const timer = setInterval(async () => {
      if (busy || !scan || video.readyState < 2) return;
      busy = true;
      try {
        canvas.width = video.videoWidth;
        canvas.height = video.videoHeight;
        ctx.drawImage(video, 0, 0);
        const codes = await detector.detect(canvas);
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
    scan.timer = timer;
  });
})();
