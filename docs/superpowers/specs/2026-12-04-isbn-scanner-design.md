# ISBN camera scanner

## Context
Typing an ISBN into Autofill by hand is tedious when the book is in your hand. The Autofill modal gets a scan button. It opens the rear camera, reads the EAN-13 barcode on the back cover and fills in the ISBN field.

Decisions made with the user:
- **Browser's built-in reader only** (`BarcodeDetector`, ean_13). No library is added. Where the API is missing (iOS Safari, Firefox, desktop Linux/Windows Chrome), the button stays hidden.
- **Fill the field only.** The user still presses Autofill.
- **Layout:** an icon-only yellow button at the end of the modal's action row: `[Cancel] [Autofill] [scan]`.

Alternatives rejected: a copied-in zxing-js fallback (about 400 KB extra; it would work on iPhone), and taking a photo for the server to decode with gozxing (works over plain HTTP, but no live preview).

## Behaviour
- Camera access needs a secure context: HTTPS, or localhost in dev (`adb reverse tcp:7331 tcp:7331` for a phone).
- All logic lives in `web/static/js/app.js`, since the security policy forbids inline scripts.
- Only Bookland codes are accepted (`/^97[89]\d{10}$/`), so price and store barcodes are skipped. The detector already checks the EAN check digit.
- The camera is released on a successful scan, on "Stop scanning", when the modal closes (backdrop, Escape, Cancel), and when htmx swaps `#modal`.
- A camera error (permission denied, no camera) shows a toast.
