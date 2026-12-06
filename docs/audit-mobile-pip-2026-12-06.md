# Audit: Mobile-Support & Picture-in-Picture (2026-12-06)

Scope: Room-Seite (`frontend/src/routes/room/[roomId]/+page.svelte`), `YouTubePlayer.svelte`, `PlayerBar.svelte`, globale Styles/Layout, `app.html`, Manifest. Reine Code-Analyse, keine Device-Tests. Punkte mit **(verifizieren)** hängen an Browser-Verhalten, das nur auf echten Geräten belastbar prüfbar ist.

Grundproblem vorweg: Das Video läuft in einem **cross-origin YouTube-iframe**. Wir haben keinen Zugriff auf das `<video>`-Element, also kein `video.requestPictureInPicture()`, keine eigene Media-Session für das tatsächlich spielende Frame, kein `disablePictureInPicture`-Override. Jede PiP-Lösung muss darum herum gebaut werden.

---

## Teil A – Picture-in-Picture / Tab- und App-Wechsel

### Ist-Zustand

- Der „Mini-Player“ (`PlayerBar` → `PictureInPicture`-Icon, Taste `I`) ist nur `position: fixed` **innerhalb des Tabs**. Bei Tab-/App-Wechsel ist er weg. Das Icon suggeriert echtes PiP.
- `YouTubePlayer.svelte:511` setzt `allow="autoplay; encrypted-media; picture-in-picture"` erst in `onReady`. Permissions Policy wird beim Laden des iframes eingefroren – die Zeile ist wirkungslos und würde beim nächsten iframe-Navigate sogar Features entfernen, die die IFrame-API selbst setzt (`web-share`, `clipboard-write`, `accelerometer`, `gyroscope`). → entfernen.
- Media Session (`+page.svelte:205–236`, `940–975`) wird im **Top-Frame** gesetzt, die Medienwiedergabe passiert aber im iframe. Ob Chrome/Safari Metadaten und Action-Handler des Top-Frames für die Hardware-Tasten/Lockscreen nehmen, ist nicht garantiert **(verifizieren)** – `docs/limitations.md` erwähnt das bereits als manuellen Check.

### Was pro Plattform realistisch geht

| Plattform            | Weg                                                                                      | Aufwand                   | Bemerkung                                                                                                                                                                                                                                            |
| -------------------- | ---------------------------------------------------------------------------------------- | ------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Chrome/Edge Desktop  | **Document Picture-in-Picture API** (`documentPictureInPicture.requestWindow`)           | M–L                       | Einziger Weg für ein _eigenes_ PiP-Fenster mit Sync, Skip-Button, Reactions.                                                                                                                                                                         |
| Chrome/Edge Desktop  | Auto-PiP bei Tab-Wechsel via `mediaSession.setActionHandler('enterpictureinpicture', …)` | S (auf Doc-PiP aufbauend) | Öffnet Doc-PiP ohne User-Geste beim Tab-Wechsel. Greift nur, wenn Chrome die Top-Frame-Media-Session als aktiv ansieht **(verifizieren)**.                                                                                                           |
| Firefox Desktop      | Firefox' eigener PiP-Toggle auf dem iframe-Video                                         | 0                         | Funktioniert out of the box; Sync läuft weiter, weil das iframe im Tab bleibt. Nur dokumentieren/Hinweis.                                                                                                                                            |
| Safari macOS         | Natives PiP über Audio-Icon in der Adressleiste / Kontextmenü                            | 0                         | Wie Firefox: iframe bleibt im Tab, Sync läuft weiter.                                                                                                                                                                                                |
| Android Chrome       | Natives Video-PiP beim Home-Wechsel, **nur wenn ein Video im Fullscreen ist**            | S                         | Unser Fullscreen (`playerWrap.requestFullscreen()`) wrappt ein `div` mit iframe + Overlays; ob Chrome das als „effectively fullscreen video“ erkennt, ist offen **(verifizieren)**. YouTubes eigener Fullscreen-Button im iframe löst es sicher aus. |
| iOS/iPadOS Safari    | Natives PiP nur aus YouTubes eigenem (nativen) Video-Fullscreen                          | 0–S                       | Wir können es nicht programmatisch auslösen. Hinweis-UI möglich.                                                                                                                                                                                     |
| iOS PWA (standalone) | wie Safari, Hintergrund-Audio wird beim App-Wechsel pausiert                             | –                         | Systemgrenze.                                                                                                                                                                                                                                        |

### Empfehlung Document PiP (Desktop Chromium)

Machbar, aber mit einem harten technischen Punkt:

1. **iframe kann nicht verschoben werden.** Ein iframe in ein anderes Dokument zu hängen lädt ihn neu (`moveBefore()` erhält den Zustand nur innerhalb desselben Dokuments). Der Player muss im PiP-Fenster **neu instanziiert** werden – mit einer eigenen YouTube-IFrame-API-Instanz _in_ `pipWindow` (die API empfängt `postMessage` vom iframe nur in dem Window, das den iframe enthält). Konsequenz: `YouTubePlayer` braucht einen `hostWindow`/`hostDocument`-Parameter statt `window`/`document`, und `loadYouTubeAPI()` muss pro Window laden. Der Sync-Code (`expectedPosition()`, Preload, Drift-Nudge) übernimmt den Rest – ein Wechsel kostet ~1–2 s Laden plus einen Resync.
2. **Referrer-Risiko (Fehler 153).** Das PiP-Dokument ist `about:blank`. Requests aus einem `about:blank`-Dokument tragen nach Fetch-Spec dessen URL als Referrer-Quelle → kein `Referer`. YouTube quittiert Embeds ohne Referrer inzwischen mit Fehler 153 (wird in `YouTubePlayer.svelte:1099` schon behandelt). **Vor jedem weiteren Aufwand einen 30-Minuten-Spike machen:** `requestWindow()`, `youtube-nocookie`-Embed darin, prüfen ob er spielt. Falls 153: PiP-Variante „nur Steuerung“ (Titel, Fortschritt, Play/Pause, Skip, Reactions, Chat-Ticker) ist dann das Maximum – das Video bleibt im Tab und läuft dort synchron weiter, was allein beim Tab-Wechsel aber wenig bringt.
3. **Autoplay mit Ton im PiP-Fenster** braucht User Activation; `requestWindow()` selbst braucht eine Geste. Ob die Aktivierung für den neuen iframe reicht, **(verifizieren)** – sonst greift unser bestehender „Tippen zum Mitschauen“-Scrim, der im PiP-Fenster mitgerendert werden muss.
4. Styles: Theme-CSS-Variablen und Komponenten-Styles müssen in `pipWindow.document` kopiert werden (alle `document.styleSheets` → `<style>`/`<link>` klonen); `pagehide` des PiP-Fensters → Player im Tab neu aufbauen.
5. Feature-Detection: `'documentPictureInPicture' in window`; sonst bleibt der bisherige In-Tab-Mini-Player.

Reihenfolge: Spike → wenn Video geht: Doc-PiP hinter dem bestehenden Mini-Player-Button (Fallback In-Tab) → danach `enterpictureinpicture` für Auto-PiP bei Tab-Wechsel.

### Hintergrund-Verhalten (Tab/App gewechselt, ohne PiP)

- **Zombie-WebSocket nach Rückkehr (mobil, wichtig).** iOS/Android frieren Hintergrund-Tabs ein; der Socket ist danach oft tot, `readyState` aber noch `OPEN`. `onVisibility` (`+page.svelte:842`) und `onPageShow` reconnecten nur bei `!socket`. Es gibt keinen clientseitigen Liveness-Check (Server-Pings beantwortet der Browser unsichtbar, Server-Read-Deadline 70 s). Folge: Nach Rückkehr ggf. bis zu ~70 s+ kein Sync, Befehle verpuffen.
  → Bei `visible`/`pageshow`/`resume`: wenn letzte Server-Nachricht > ~15 s alt, eine App-Level-Ping-Nachricht senden und ohne Antwort binnen ~3 s hart reconnecten. Zusätzlich `document.addEventListener('resume', …)` (Chrome Page Lifecycle, `freeze`/`resume`) behandeln.
- `YouTubePlayer` drosselt den Monitor im Hintergrund auf 2 s – sinnvoll. Chrome-„Intensive Throttling“ (1×/min nach 5 min) greift bei hörbaren Tabs nicht; bei pausiertem Raum schon. Unkritisch, da Server-Events per WS-Handler sofort ankommen und `forceResync('visible')` beim Zurückkehren läuft.
- Natürliches Queue-Ende braucht einen aktiven Browser (bereits in `limitations.md`). Auf Mobile pausiert das Video im Hintergrund → in reinen Mobile-Räumen hängt die Queue am Videoende, bis jemand zurückkommt. Dokumentieren oder serverseitigen Fallback über die bereits gespeicherte Dauer (`011_queue_next_duration.sql`) erwägen.

---

## Teil B – Mobile Layout & Interaktion

### P0 – echte Bugs

1. **`viewport-fit=cover` fehlt** (`app.html:5`). Ohne das liefert `env(safe-area-inset-*)` auf iOS immer `0`. Alle Safe-Area-Paddings (Bottom-Nav `+layout.svelte:384`, `#main`, Mini-Player, Toasts, SocialToasts) sind auf iPhones mit Home-Indicator wirkungslos – die Bottom-Nav sitzt unter dem Home-Indicator, im Querformat unter der Notch.
   → `<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover,interactive-widget=resizes-content" />` und prüfen, dass nichts sonst randlos wird (Header braucht dann `padding-top: env(safe-area-inset-top)` nur im Standalone-Modus).
2. **Landscape-Phone: Player größer als Viewport.** Bei 580–900 px Breite ist der Stage `position: sticky` und volle Breite. iPhone quer (844×390): 16:9 bei 844 px = 475 px Höhe > 390 px Viewport. Der sticky Player deckt alles ab, Steuerung/Queue sind nicht erreichbar.
   → `@media (max-height: 500px) and (orientation: landscape)`: Player `max-height: calc(100dvh - var(--site-header-height))`, Breite per `aspect-ratio` begrenzen, `sticky` aufheben oder Zweispalten-Layout (Player links, Panel rechts) – Querformat ist auf dem Handy _der_ Schau-Modus.
3. **Fullscreen-Button auf dem iPhone kaputt.** iPhone-Safari hat keine Element-Fullscreen-API (`requestFullscreen` undefined) → Klick zeigt nur „Vollbild ist hier nicht verfügbar“. Ältere iPadOS brauchen `webkitRequestFullscreen`; `onFullscreenChange` (`+page.svelte:936`) hört nur auf das unpräfixierte Event.
   → Feature-Detection (`document.fullscreenEnabled || document.webkitFullscreenEnabled`), präfixierte Fallbacks, und auf dem iPhone stattdessen **Pseudo-Fullscreen**: `.player-wrap` als `position: fixed; inset: 0; height: 100dvh` mit Overlays (Skip, Reactions), plus Hinweis „Für Bild-im-Bild den Vollbild-Button im Video nutzen“.
4. **iOS zoomt beim Fokus in Eingabefelder** (font-size < 16 px): AddBar-Input `0.95rem` (`AddBar.svelte:290`), Chat-Textarea `0.9rem` (`ChatPanel.svelte:468`), vermutlich weitere Inputs. Nach dem Zoom bleibt die Seite gezoomt.
   → Auf `(pointer: coarse)` mind. `font-size: 16px` für `input, textarea, select`.
5. **Tastatur verdeckt Chat-Eingabe.** Chat-Panel `height: 62vh`, keine `visualViewport`-Behandlung. Auf iOS schiebt die Tastatur das Layout nicht; der sticky Player + 62vh Chat passen nicht in den verbleibenden Platz.
   → `interactive-widget=resizes-content` (Android) + `dvh`-Einheiten; für iOS `visualViewport.resize` → CSS-Variable `--kb-inset`; während Chat-Fokus Player im Mobile-Layout ggf. auf kompakte Höhe schrumpfen.

### P1 – deutliche UX-Verbesserungen

6. **`vh` statt `dvh/svh`**: `room.css:105` (`100vh`), Side-Column `calc(100vh - …)`, Fullscreen `max-height: 100vh`, `base.css:22`, Theater `70vh`. Auf Mobile springt die Höhe mit der Browser-Leiste. → `dvh` mit `vh`-Fallback.
7. **Fullscreen + Orientation**: Nach `requestFullscreen()` auf Android `screen.orientation.lock('landscape')` versuchen (fehlertolerant), beim Verlassen `unlock()`. Optional: Gerät quer drehen während Wiedergabe → automatisch Fullscreen (nur mit Opt-in, sonst stört es Chat-Nutzer).
8. **Scrubber-Touch-Target zu klein**: Track 6 px, unsichtbarer Range-Input `inset: -8px` → ~22 px. → auf `(pointer: coarse)` ≥ 44 px Trefferfläche, Thumb beim Ziehen sichtbar, Zeit-Tooltip während Drag. `onchange` feuert erst beim Loslassen – gut, beibehalten.
9. **Lautstärke auf Mobile**: Slider ist < 580 px ausgeblendet (richtig für iOS, das `setVolume` ignoriert), aber Mute-Button bleibt. OK – aber auf Android wäre der Slider nutzbar. Kein Handlungsbedarf außer ggf. Hinweis.
10. **Hover-only-Verhalten**: Volume-Reveal per `:hover`, `title`-Tooltips als einzige Erklärung (Sleep-Timer, Ambilight, Speed). Auf Touch nicht sichtbar. → Hover-Effekte in `@media (hover: hover)` kapseln (verhindert auch „klebende“ Hover-States nach Tap, z. B. `.reaction-bar button:hover { transform: scale(1.22) }`), Labels für Icon-Buttons auf Touch per Long-Press oder kurzer Text.
11. **Mini-Player auf Mobile** ist ab ≤ 900 px weitgehend redundant (Stage ist ohnehin sticky) und überlagert in 420 px Breite fast den ganzen Screen. → Auf Mobile Button ausblenden oder Mini-Player dort kleiner (≈ 45 vw) und per Drag verschiebbar/an Ecken snappen.
12. **Gesten im Player fehlen**: Doppeltipp links/rechts ±10 s (für alle, Seek-Permission respektieren), Tipp zum Ein-/Ausblenden der Overlays im Fullscreen. Das iframe schluckt Touch-Events → braucht transparentes Overlay nur in Randzonen, damit YouTube-Controls bedienbar bleiben. Erst nach Spike, da YouTube-Controls kollidieren können.
13. **`-webkit-tap-highlight-color: transparent`** + `touch-action: manipulation` global für Buttons (kein 300 ms Delay-Restrisiko, kein grauer Tap-Blitz).
14. **Queue-Drag** ist auf Touch korrekt ausgeblendet; Up/Top-Buttons existieren. Optional: Long-Press-Drag via Pointer Events.

### P2 – PWA / Polish

15. `app.html`: `<meta name="theme-color">` (inkl. `media="(prefers-color-scheme: dark)"`-Variante, passend zum Theme dynamisch setzen), `apple-mobile-web-app-capable`/`mobile-web-app-capable`, `apple-mobile-web-app-status-bar-style`. Manifest: `"orientation": "any"`, `maskable`-Icon, `"display_override": ["window-controls-overlay","standalone"]` optional.
16. Kein Service Worker → keine Installierbarkeit in manchen Chromium-Varianten, kein Offline-Shell. Minimaler SW (nur App-Shell, **kein** Caching von API/WS) würde reichen.
17. Screen Wake Lock während laufendem Raum, wenn Video pausiert ist (Countdown, „Wait for everyone“, Chat) – solange Video spielt, hält das iframe den Screen meist selbst wach **(verifizieren)**.
18. Haptik (`navigator.vibrate`, nur Android) bei Reactions/Skip optional.

---

## Teil C – Tests

- Playwright hat nur Desktop-Projekte (`playwright.config.ts:17–20`); Mobile wird punktuell per `setViewportSize` getestet (`room.spec.ts:422`, `791`). → Projekte `Pixel 7` und `iPhone 14` (WebKit) ergänzen, plus Landscape-Case (844×390) mit Assertion „Player-Höhe ≤ Viewport-Höhe“ und „Play-Button im Viewport“.
- Manuelle Device-Checkliste in `docs/testing.md` erweitern: iOS Safari (Fullscreen/PiP aus YouTube-Controls, Rückkehr aus Hintergrund → Sync < 3 s), Android Chrome (Home-Wechsel im Fullscreen → PiP), Desktop Chrome (Doc-PiP, Auto-PiP bei Tab-Wechsel), Firefox (nativer PiP-Toggle, Sync läuft weiter).

---

## Priorisierte Roadmap

| #   | Maßnahme                                                                         | Aufwand | Wirkung                            |
| --- | -------------------------------------------------------------------------------- | ------- | ---------------------------------- |
| 1   | `viewport-fit=cover` + `interactive-widget`                                      | XS      | Safe-Areas funktionieren endlich   |
| 2   | Inputs ≥ 16 px auf Touch                                                         | XS      | kein Zoom-Bug                      |
| 3   | `allow`-Hack in `onReady` entfernen                                              | XS      | Korrektheit                        |
| 4   | Landscape-Layout für Phones                                                      | S       | Querformat überhaupt nutzbar       |
| 5   | Fullscreen: Detection, webkit-Präfix, iPhone-Pseudo-Fullscreen, Orientation-Lock | S       | Fullscreen auf allen Geräten       |
| 6   | WS-Liveness bei `visible`/`pageshow`/`resume`                                    | S       | schneller Resync nach App-Wechsel  |
| 7   | `dvh`, `(hover: hover)`, Tap-Highlight, Scrubber-Target                          | S       | Touch-Feeling                      |
| 8   | Keyboard/VisualViewport für Chat                                                 | S–M     | Chat auf iOS nutzbar               |
| 9   | **Spike Document PiP** (Referrer/153, Autoplay)                                  | XS      | entscheidet über 10                |
| 10  | Document PiP + Auto-PiP bei Tab-Wechsel (Chromium Desktop)                       | M–L     | echtes Bild-im-Bild über Tabs/Apps |
| 11  | Mobile E2E-Projekte + Device-Checkliste                                          | S       | Regressionen verhindern            |
| 12  | PWA-Polish, Wake Lock, Gesten                                                    | M       | Nice-to-have                       |
