# Changelog

All notable changes are documented here. KoalaParty follows semantic versioning.

## [0.20.0] - 2026-12-29

### Added

- **Optional Koala mascot overlay (PR #87 by Skrockle):** Added a pure event-driven koala mascot reducer (`mascot.ts`) and `MascotOverlay.svelte` that reacts only to room playback state and reactions (watching, waiting, laughing, surprised, cheering on bursts, sleepy after 5 idle minutes). Configurable under Settings as **opt-in** (`default: off`), migrated to `#lib/*` imports, cleaned up on unmount via `onMount`, positioned cleanly without colliding with player bottom-corner overlays, hidden when idle/mini-player, and fixed so unmapped reactions never freeze base mood transitions.
- **SQLite migration `013_indexes.sql`:** Added indexes on `rooms(owner_identity_id)`, `room_bans(account_id)`, and `room_invites(account_id)`, plus `playback_states.start_seconds` so looped videos retain their original start offset.

### Security

- **Hardened social, moderation & account endpoints:** Prevented blocked users from deleting someone else's block via `remove` and hid incoming blocks in `GET /api/friends`; rejected self-actions in `friendAction`; prevented room admins from kicking/banning/demoting other admins or themselves; restricted `queue.vote_skip` to active WebSocket viewers and disallowed member skip-voting in `host` mode; added rate limiters on password change, account deletion, friend actions, invites, room reads, and WebSocket upgrades; sanitized `admin.go` database error responses; checked `hub.canAdd` before `joinAndSnapshot`/upgrade; added bounds checks and `BeginTx` in `adminSettings`/`delistReport`; rejected durations `< 1s` in `media.duration`/`playback.ended`; stripped Unicode bidi overrides and capped newlines in chat; allowed `KOALAPARTY_TRUSTED_PROXIES=none`; and defaulted `docker-compose.yml` to `KOALAPARTY_PRODUCTION=true` / `KOALAPARTY_COOKIE_SECURE=true`.
- **Backup safety & permissions:** `database.Verify` now checks that the path exists as a regular file and opens SQLite read-only (`mode=ro`) instead of creating an empty DB on missing restore sources; backups are `chmod 0600`.
- **CodeQL Action security update (replaces PR #85 & #86):** Bumped both `github/codeql-action/init` and `analyze` together to `v4.39.7` (`GHSA-r4rr-x8p7-qv2x` / CLI `2.27.7`) and grouped `github/codeql-action/*` in `.github/dependabot.yml` so Dependabot updates them atomically.

### Fixed

- **Playback sync & YouTube player reliability:**
  - Fixed loop/replay freeze where `endedMediaId` and SponsorBlock cooldowns were not reset when `playbackRevision` changed on the same video.
  - Changed `Referrer-Policy` from `no-referrer` to `strict-origin-when-cross-origin` and set `referrerpolicy` on the YouTube iframe to prevent YouTube embed Error `153`.
  - Always sent `mediaId` with manual `queue.skip`, hotkey `n`, Media Session `nexttrack`, and scheduled start so they check `playback_states.revision` instead of silently failing on unrelated room revisions.
  - Detected standard live streams (`duration === 0` while playing ≥ 3 s) to avoid VOD drift-seek loops.
  - Prevented `presence.state` rate limiting from silently dropping transitions out of `buffering` (avoids stuck `waitForAll` pauses).
  - Converted SponsorBlock `segmentCache` from FIFO to true LRU and rate-limited rejected skip resyncs to stop 6-second snap-back loops.
  - Routed `forceResync` and `finishPreload` through `programmaticSeekTo()` and added `preload` to `YouTubePlayer`'s reactive effect dependencies; preserved `guard()` before `pauseVideo()`; added start-watchdog buffer-progress checks, keyframe-snap backoff, 3-strike `nudgeUnsupported`, and throttled `onDiagnostics`.
  - Made `playItemNow` atomic via `removeItemId` in `queue.play_now`.
  - Preserved `start_seconds` when looping videos, cleared `pinned` on non-pin reorder, validated `player.pause(reason: "wait")` against `wait_for_all`, checked skip-vote threshold on disconnect, serialized out-of-order hub broadcasts by revision, and clamped client countdowns against local clock jumps.
  - Triggered `syncClock()` on `online`, `resume`, and `pageshow`, plus desktop wake reconnect after ≥ 60 s hidden.
- **Background workers & YouTube API safety:** Passed shutdown context to `enrichTitles`/`enrichSegments`, added global concurrency semaphore and in-flight deduplication to `enrichTitles`, capped playlist import pagination at 5 pages with cycle detection, fixed IPv6 `[::]:` healthcheck parsing, fixed `exchangeIdentity` 400 status/control-char cleaning/concurrent insert race, checked duplicate account/username before Argon2id in `register`, checked UTF-8 rune count in `hashPassword`, and added 3 s context timeout to `/api/ready`.
- **Frontend bugs, UX, performance & i18n:**
  - Fixed `focusTrap` focusing destructive action buttons on `alertdialog` and filtered disabled/hidden elements.
  - Fixed `Escape` closing fullscreen/mini-player inside inputs/settings/popovers and extended shortcut `onControl` guards for ARIA roles and IME composition.
  - Fixed `ChatPanel` duplicate-key crash in mention autocomplete (`identityId` key), IME handling, ARIA listbox/option wiring, and space-containing display names.
  - Fixed Safari `Invalid Date` / timezone parsing with shared `parseServerDate()` in `ActivityPanel` and `/admin`.
  - Fixed `/account` emoji avatar slicing and wrapped `localStorage.removeItem` in `try/catch`.
  - Fixed `LiveDemo` leaked inner timeouts and background ticker polling.
  - Fixed `api.ts` parallel 401/403 clobbering fresh principals, case-sensitive method check, and `Content-Type` override.
  - Fixed `AddBar` stale search race (`AbortController`) and IME `Enter`, `InviteDialog`/`QueuePanel`/`SettingsPanel` double-submit guards, `SleepTimerPopover` reactive options + `aria-pressed`, `RecapDialog` delayed `revokeObjectURL` + dynamic host, `RoomHeader` trimmed rename, `r/[slug]` 404 vs. network error handling, `share` `$derived` query params, `room.ts` scheme-less URL parsing + hour durations + `.ics` CRLF sanitizing, `ambilight.ts` strict hex/https checks + error eviction, `clock.ts` monotonic RTT + timeout, `remindMe` 32-bit `setTimeout` overflow, `reportEnded` `disposed` check, `recapStats` gated by `recapOpen`, `skipCue` gated by `sponsorBlock`, `base.css` mobile `background-attachment: scroll`, `+layout.svelte` reactive `principal` + `r.ok` check, and localized remaining hardcoded UI strings.

## [0.19.1] - 2026-12-27

### Changed

- **Structural landing-page decluttering:** Replaced stacked box-on-box sections below the fold with open borderless editorial layouts separated by subtle hairlines — removed the outer box and grey side-pillar bug on the 4-column highlights strip, turned the comparison table into a clean two-column hairline list, condensed the KoalaSync promo into a single compact strip with an inline logo row (no outer box, corner blob, or 8 individual brand cards), softened the `LiveDemo` frame, and kept the Join card submit button secondary until the user enters a link or code.
- **Calmer room UI:** Removed card borders inside `SettingsPanel` in favor of clean hairline dividers, removed the redundant pill border around `.reaction-bar`, and lowered `.player-note` visual weight.

## [0.19.0] - 2026-12-27

### Added

- **Tactile motion & micro-interaction system (`motion.css`, `motion.ts`):** Every button, link button, and menu summary now plays a subtle spring press rebound with a personality-matched icon micro-animation (settings gear turn, sync/shuffle spin, invite/send/skip nudge, vote/save hop, bell/delete wiggle, sparkle twinkle, sleep/theme rock, emoji hop) via a single lightweight delegated listener, fully respecting `prefers-reduced-motion`.
- **SQLite performance indexes (`012_indexes.sql`):** Added indexes for maintenance cleanup (`room_events(created_at)`, `sessions(expires_at)`, `rooms(deleted_at, last_active_at)`), room library lookups (`room_members(identity_id)`), media references (`room_queue_items(media_id)`, `playback_states(current_media_id)`), and admin reports (`room_reports(resolved_at, created_at DESC)`).

### Changed

- **Minimalist modern GUI redesign:** Removed the busy background grid (and kept OLED dark mode pure `#000000`), tightened radii/shadows/borders across `tokens.css` and `base.css`, compacted the site header with a single Appearance popover (theme mode + design picker) while keeping the language switcher directly reachable, grouped `PlayerBar` controls with a hairline divider and active-state dots, switched room side tabs to underline indicators, refined `RoomHeader`, `AddBar`, `QueuePanel`, `ChatPanel`, `PeoplePanel`, `SettingsPanel` (custom spring toggle switches), `AmbilightPopover`, `SleepTimerPopover`, and the landing page without removing any functionality.
- **Much faster frontend builds & cleaner SvelteKit 3 setup:** Converted all 19 `phosphor-svelte` barrel imports to direct `phosphor-svelte/lib/*` subpath imports (build time dropped from ~13.2s / 3,266 SSR transforms to ~1.4s / 311 transforms) and migrated `$lib/*` to Node subpath imports (`#lib/*`), eliminating SvelteKit's `config_option_deprecated_alias` and `tsconfig_invalid` warnings.
- **CI & release alignment:** Aligned `.github/workflows/ci.yml` and `.github/workflows/release.yml` with the pinned `Dockerfile` runtime versions (`go 1.27.5`, `node 26`).
- **Repo hygiene:** Added `.codeql-scan/` to `.gitignore`.

### Fixed

- **SponsorBlock skip & jump-back loop:** Eliminated the chain of sync bugs that caused SponsorBlock skips to bounce viewers backwards in a loop. All programmatic seeks now track a settling window (`resolveProgrammaticSeek` in `playerSync.ts`) so YouTube keyframe snaps no longer emit phantom local user seeks back into the sponsor segment; overlapping/adjacent segments are merged atomically on both client and server (`mergeSponsorSegments`, `mergedSponsorEnd`); segments have per-segment cooldown deduplication that clears only on genuine rewind; skips clamp to video duration and only trigger while both player and server are playing past any countdown; duplicate in-flight `seekTo()` calls are suppressed; hard drift seeks respect a cooldown; and rejected `player.sponsor_skip` calls trigger a clean resync when no winning snapshot arrived.
- **Volume slider could not reach 0% or 100%:** Global `input` border/padding rules in `base.css` were squeezing the compact range slider inside a bordered box with ~25px of dead horizontal padding. Scoped base input styles away from `range`, `checkbox`, `radio`, and `color`, built a custom edge-to-edge volume track with live fill, and restored `lastNonZeroVolume` when unmuting after dragging to `0` (with synced `aria-label`/`title`).
- **Room & UI bugs from fullstack audit:** Fixed the dead "Play next now" button (`caps['queue.skip']`), chat notification sounds stopping after 200 messages (ID tracking instead of array length), sleep timer leaking across route changes (and guarded by `playback.play_pause`), stale `roomId` on direct room-to-room navigation, skipped `seenEvents` updates on fullscreen exit, synchronous `URL.revokeObjectURL()` on downloads, unprotected `mediaSession.setActionHandler` teardown, `QueuePanel` loop button layout, `content-visibility: auto` clipping `position: fixed` room menus, admin tab hover contrast and checkbox sizing, mobile wrapping on `account`/`login`/`register`/`admin`/`SettingsPanel`, and ArrowLeft/ArrowRight guards inside sliders/radiogroups.
- **Backend security, reliability & performance:** Fixed rate limiter global map wipe & added IPv6 `/64` bucketing; bounded Argon2id concurrency with a semaphore and consolidated hash/verify helpers; added `X-Frame-Options: DENY` and conditional HSTS headers; rate-limited `/api/discover`; added constant-time CSRF comparison; fixed UTF-8 rune truncation for video titles; broadcast admin `delistReport` access updates; cached `index.html` in memory; eliminated the `adminStats` N+1 query and redundant last-disconnect snapshots; added `broadcastExcept` to stop duplicate initial snapshots; added timeouts on WebSocket disconnect DB cleanup; included queue item `duration` in room snapshots; honored `queue_loop` on `queue.vote_skip` with `maxQueueItems` protection; logged maintenance errors with `rowid DESC` tie-breaker and `AND deleted_at IS NULL`; and added missing `rows.Err()` checks.
- **Auth client retry bug:** `api()` now retries HTTP 401 only for `authentication_required` instead of doubling wrong-password requests.

## [0.18.2] - 2026-12-06

### Fixed

- **Videos did not start in background tabs:** When a new video began (after a countdown or when the queue advanced) while the room was open in a background tab, the start could stall because the browser throttles the tab and the YouTube iframe. KoalaParty took that for a blocked autoplay, gave up after three quick attempts and only started the video once the tab was opened again. A hidden tab now retries every 4 seconds until the video plays, the "tap to join" prompt is reserved for visible tabs, and the start watchdog waits instead of reloading the video or showing an error nobody sees. (Tabs that were never shown at all are still held back by Chrome itself.)
- **Stale connection after switching apps on a phone:** Mobile browsers freeze background tabs and silently drop their WebSocket, which still looks open; nothing synced until the server's 70-second deadline. After a page resume, or after at least 30 seconds in the background on a touch device, the room now reconnects quietly and fetches a fresh snapshot.
- **Fullscreen on iPhone:** iPhone Safari cannot fullscreen page elements, so the button only showed an error. It now opens a full-viewport player with its own close button and a one-time tip to use the video's own fullscreen button for picture-in-picture. The prefixed WebKit fullscreen API is used where the standard one is missing, and Android phones turn to landscape in fullscreen.
- **Phones held sideways:** The sticky full-width player was taller than the screen (475 px on a 390 px high display) and covered every control. In landscape it now fits the screen and scrolls with the page.
- **Safe areas on iPhone:** Without `viewport-fit=cover`, every safe-area inset was zero, so the bottom navigation sat under the home indicator. Content now also stays clear of the notch in landscape.
- **Touch details:** Text fields no longer make iOS zoom in (16 px on touch screens), buttons no longer stay stuck in their hover pose after a tap or flash grey, heights follow the dynamic viewport (`dvh`) as the browser bars come and go, and the progress bar has a 44 px touch target.

### Changed

- The player no longer rewrites the iframe's `allow` attribute after it loaded; a permissions policy is fixed at load time, so the rewrite never had an effect.
- Added a mobile and picture-in-picture audit (`docs/audit-mobile-pip-2026-12-06.md`) with the roadmap towards a real picture-in-picture window.

## [0.18.1] - 2026-12-05

### Fixed

- **Ambilight starved the page without a GPU:** The gradient modes (Aurora, video-adaptive, custom colour) ran a `filter: blur()` over animated content, which has to be recomputed every frame. With software rendering this dropped a room from 60 to about 10 fps and blocked Firefox's main thread for tens of milliseconds at a time, so on busy machines clicks and typing arrived late or seemed to do nothing (the cause of the intermittent Firefox failures on CI). Radial gradients that run out to transparent are already soft, so these modes no longer use a filter; the mask and opacity now sit on a still frame and only an inner layer moves by transform, and the Aurora blobs no longer need `mix-blend-mode`. Measured on one CPU in Firefox: main-thread lag from 44 ms to 1 ms, frame time halved; Chromium back to 60 fps. Only the thumbnail mode, which never animates, still blurs. The slow glow motion is also stepped at 4 fps instead of running at full frame rate, which roughly halves the Ambilight's CPU use in Firefox (Aurora 98 % to 54 % of one core, video-adaptive 97 % to 48 %); at this speed and softness the steps are not visible.

### Changed

- **CI:** Failed browser tests now upload their Playwright traces as a workflow artifact, so a failure on a runner can be replayed instead of guessed at.

## [0.18.0] - 2026-12-04

### Added

- **Fullscreen skip overlay:** The player bar is not part of the fullscreen element, so fullscreen used to offer only a 12-second mini card. A large next-video button now sits above YouTube's controls with the queued thumbnail and title, and it arms itself for the outro: from 15–45 s before the end (8% of the runtime) or as soon as SponsorBlock reports an outro, it grows into a prominent call-to-action with a live countdown ("Outro detected" / "Next in 12s"). Dismissable per video, and <kbd>N</kbd> skips from anywhere in the room.

### Changed

- **Ambilight polish:** The video-adaptive mode now averages the four quadrants of the thumbnail instead of reading single corner pixels and lifts dark or muddy averages into a luminous band, so dark videos still glow in their own colours. Palette changes between videos cross-fade smoothly, the glow settles down while playback is paused, the custom colour now breathes gently while playing, and light themes get a softer glow. Sampled palettes are cached per thumbnail.
- **Ambilight popover:** Mode buttons sit in an even grid ("Off" spans the last row), selected mode and colour are announced via `aria-pressed`, and all controls show the focus ring.
- **Skip overlay:** Sits clear of YouTube's own fullscreen controls, keeps its contrast on every theme (light accents are lifted on the always-dark card), shows a shrinking countdown bar and a soft pulse in the outro, and the hide button got a larger tap target.

### Fixed

- **SponsorBlock skipped only sometimes:** A slow, rate-limited or failed SponsorBlock lookup (the public API often needs several seconds) was cached for an hour as "this video has no segments", so the video never skipped. Failures are now told apart from a real "no segments", retried with backoff while the room is watching (3 attempts, 12 s each instead of 5 s), and only held back for 30 s; a confirmed empty result is re-checked after 20 minutes so freshly submitted segments arrive.
- **SponsorBlock stopped after an hour:** Expired cache entries vanished from room snapshots, so the next broadcast wiped the segment list of anyone still watching a long video. Known segments are now kept until a refresh replaces them, and a failed refresh never discards them.
- **SponsorBlock depended on one viewer:** Only viewers allowed to seek could trigger a skip, so rooms with restricted seeking (or a host with a throttled background tab) watched sponsor segments. Every viewer now reports the segment through a new `player.sponsor_skip` command; the server checks it against its own SponsorBlock data, the room setting and the shared clock, so it can only ever jump to the end of a real segment being played and never becomes a free seek. Background reports never show error toasts.
- **SponsorBlock large prefix buckets:** The hash-prefix response limit was raised from 512 KB to 8 MB; truncated buckets used to fail to decode.
- **Horizontal page overflow:** In theater mode the ambient glow widened the page, and on 390 px phones the player bar was one pixel too wide. The page now clips horizontal overflow (`overflow-x: clip`, which also stops mobile Safari from panning sideways and keeps sticky elements working) and the player bar is a little more compact on small phones.
- **Ambilight hard edges:** A masked element is clipped to its own box, so the blur spill-over still ended in a straight line above and beside the player. The glow now has room to fade and uses a feathered rectangular mask that reaches zero exactly at the edge.
- **Ambilight performance:** The adaptive mode no longer animates `filter` (which re-rasterised the whole blurred layer every frame), and dragging the brightness or softness slider no longer re-fetches and re-samples the thumbnail on every input event.

## [0.17.0] - 2026-10-25

### Added

- **Sleep Timer (Schlummermodus):** Set playback to automatically pause after the current video finishes, or after 15, 30, 45, or 60 minutes. Controlled via a sleek moon icon popover in the player bar with active countdown indicators.
- **OLED Pitch Black Theme:** Added a true `#000000` pitch-black theme optimized for OLED displays, with custom deep contrast. Available in the theme picker.
- **Queue Total Duration Badge:** Header of the queue now displays the aggregate playtime badge (e.g. `· 1h 24m`) computed from queued items.
- **Floating Video Quick Reactions:** Instant reaction pill bar on video hover with top emojis (❤️, 😂, 🔥, 👏, 🍿) for 1-click reactions without leaving the player.
- **Up-Next Video Preview Card:** Floating next-up preview card during the last 12 seconds of video with thumbnail, title, countdown badge, and a 1-click "Play now" button.
- **Playback & Display Preferences:** User settings persisted in `localStorage` to toggle floating chat bubbles over video and default closed captions off.

### Fixed

- **Ambilight Sharp Rectangular Clipping:** Removed CSS `contain: layout paint` on `.ambient-container` that forced Chromium to hard-clip the blurred ambient glow at container bounds; added expanded insets with feathered radial gradient masks for organic dropoff.
- **Ambilight UI Occlusion:** Fixed stacking context issue where Ambilight painted on top of the Room Header (obscuring "Live", "In sync", "Unlisted" badges) and the Player Bar scrubber by raising header and player bar stacking contexts.
- **YouTube Closed Captions (CC) Defaulting On:** Suppressed YouTube's aggressive auto-enabled closed captions on video ready, API change, and playback state transitions, while preserving manual viewer toggle.
- **Invite Modal Copy Feedback & Scrim Fluidity:** Added immediate in-modal feedback to the Copy button (locks for 2s, displays checkmark and "Copied!"/"Kopiert!"), accessible top-right modal close button, elevated toast notifications above scrim overlays, and frosted glass backdrop blur.

## [0.16.0] - 2026-10-24

### Added

- **Customizable & dynamic Ambilight:** Atmospheric lighting behind the video player now supports multiple modes:
  - *Dynamic Aurora:* Multi-layer fluid mesh gradients that animate and breathe during playback.
  - *Video-adaptive:* Dominant corner color palette sampled from the current video thumbnail with smooth transitions.
  - *Custom color:* Choose any glow color with quick swatches (Cyan, Cyberpunk Purple, Sunset Amber, Emerald Mint, Neon Pink, Warm Gold, Arctic Frost) or a custom color picker.
  - *Thumbnail & Off modes:* Classic blurred thumbnail or complete deactivation.
  - Brightness/intensity and softness/blur controls, persisted in `localStorage` and accessible via the player bar and room settings.
- **Player volume & mute controls:** Native volume slider with smooth slide-out and instant mute toggle in the player bar, controlling the YouTube player directly. Supports keyboard shortcut <kbd>M</kbd> for mute/unmute and <kbd>I</kbd> for mini-player.
- **Chat mentions & notifications:** Typing `@` in chat opens member autocomplete with arrow key navigation. Mentions are highlighted in chat messages, messages mentioning the viewer receive subtle visual highlighting, and an optional gentle two-tone chime plays via Web Audio API. Chat sounds can be muted with a dedicated toggle button.
- **Playlist download:** Rooms can now export their full playlist as a formatted `.txt` file with video titles, URLs, and timestamps directly from the queue menu.

### Fixed

- **Sticky header jitter on 4K & Ultrawide displays:** Resolved an issue where shrinking the header on scroll caused the browser to clamp scroll height on displays with little overflow, oscillating in an infinite loop. Introduced asymmetric hysteresis, minimum scroll headroom guard, and `requestAnimationFrame` throttling.
- **Ambilight GPU & performance containment:** Isolated ambient blur layers to their own compositing plane using `contain: layout paint` and hardware acceleration. Ambient lighting is automatically paused/hidden in fullscreen and mini-player modes to save GPU and battery resources.
- **Mobile responsiveness:** Touch screens under 580px width keep the volume button as a clean 1-tap mute toggle without expanding slider overflow.

### Security

- Override `undici` to `^8.12.3` in the frontend dependencies to resolve high-severity vulnerability GHSA-4qv8-2p9j-2685 (DoS in EventSource parser).

## [0.15.4] - 2026-10-23

### Security

- Bump Go toolchain to 1.26.10 and update dependencies to fix security vulnerabilities.

## [0.15.3] - 2026-09-27

### Fixed

- A room reopened after its video ended while nobody watched no longer plays the start of the finished video for a few seconds: the end is reported right away and the next video starts directly.
- The release smoke test checks that a finished video is never replayed.

## [0.15.2] - 2026-09-27

### Fixed

- A room reopened after its video ended while nobody watched now moves on to the next video instead of looping the finished one.
- The room's fullscreen player closes when the last video ends instead of leaving an empty black screen.
- Paused viewers are aligned to the same frame (within 0.08 s), and small drift while playing is caught up from 0.12 s with a brief speed change.
- The party recap is offered as a notice with a button instead of a dialog that blocked adding the next video.
- Videos that can never play here say so instead of suggesting that a retry usually helps.
- The local CI script always tests a fresh frontend build.

### Added

- `scripts/smoke-youtube.mjs` runs the release smoke test with the real YouTube player, and a browser test covers retrying a blocked YouTube API load with **Reload player**.

## [0.15.1] - 2026-09-26

### Fixed

- Countdown preloading now really buffers: the video pauses once its first data arrived instead of at the first loading signal, which cancelled the download.
- Smooth drift correction now engages with real YouTube players, which accept in-between speeds such as 1.1× but apply them a moment later; only a player that ignores the speed falls back to seeking.
- A queue-vote browser test waits for the owner's own queue before voting.
- Code-scanning findings: a failed loop re-queue or departure record is no longer silently ignored, static files resolve strictly inside the web root, logs record only known HTTP methods and command types, and request IDs no longer have a `Math.random` fallback. Log values are stripped of line breaks and anonymous names use unbiased cryptographic randomness.
- `scripts/ci-local.sh` runs every CI and CodeQL check locally, with the browser tests in the Playwright Linux image; text files are checked out with LF on every OS.

The 0.15.0 tag was not published because its release check hit that flaky test; 0.15.1 contains everything listed for 0.15.0.

## [0.15.0] - 2026-09-26

### Added

- “Play next” now really plays next: such items are marked “Up next” and play before voted videos.
- Videos buffer during the countdown, so everyone starts at once without a loading pause.
- Small drift is caught up with a brief, barely noticeable speed change where YouTube offers a suitable rate, instead of a seek that stalls.
- The server learns each video's length, so a room left playing stops at the end and room previews no longer count past it.

### Changed

- Room updates carry only the newest 30 activity entries instead of 200, which shrinks every broadcast.
- Frontend dependencies updated (Vite, SvelteKit, Svelte, Vitest 5, jsdom 30, Playwright 1.63, ESLint and more). TypeScript stays on 6 until svelte-check supports TypeScript 7; Dependabot now skips that major update.

## [0.14.0] - 2026-09-26

### Added

- German interface, detected from the browser and switchable in the header; the privacy policy is available in German.
- Short room links (`/r/movie-night`) and a local QR code in a new invite dialog. Invite still copies the link at once.
- Room modes — Party, Cinema (hosts control playback, everyone suggests and votes) and Host only — as permission presets; individual permissions still apply on top.
- Countdown before every new video (0–5 s per room, default 3 s) so all players start on the same frame, plus “Wait for everyone”: the room pauses briefly while someone buffers and resumes together with a countdown.
- Reaction heatmap on the progress bar, party recap with a shareable image, clickable timestamps in chat that jump everyone, saved queues for account holders, “Copy as links” for any queue, and scheduled parties with a countdown, calendar file, browser reminder and automatic start.
- Ban list with unban in room settings, and anonymous display-name editing on the account page.
- A new start page with a live, animated room demo, a three-step explanation and an honest comparison; YouTube links typed on the start page open a new room with the video.
- CodeQL analysis for Go and TypeScript.

### Changed

- The room page is split into focused components (header, settings, queue, people, activity, player bar, dialogs).
- Public discovery shows only generated room names, never custom names.
- “Wait for everyone” stops waiting for a viewer after two stalls in five minutes, and never pauses someone watching alone. Scheduled parties start by the server clock.
- Video titles are looked up in small parallel batches, only for videos without a known title, and each room is refreshed once per batch instead of once per video.
- SQLite settings apply to every database connection, with `synchronous=NORMAL` for faster commits in WAL mode. Chat, presence and reactions reuse a session check from the last few seconds.

### Fixed

- Activity and history entries from the same second keep their real order.

## [0.13.0] - 2026-09-26

### Added

- Paste a YouTube link anywhere in a room, drop it onto the page, or share it to the installed app on Android to queue it instantly. Several links at once, `?t=` start times, **Play next** and **Play now** are supported, and pasting a video link on the start page opens a new room with it.
- Ephemeral live chat with unread badge, chat and join bubbles over the video, per-member chat mute, and a room-wide majority **Vote skip**.
- Player presence: see who is buffering or still needs to tap for sound.
- Room renaming for owners and admins; anonymous viewers can pick their own display name.
- Optional YouTube search and playlist import through the server when `KOALAPARTY_YOUTUBE_API_KEY` is set.
- Social toasts for joins, leaves (delayed, so reloads stay quiet) and other people's actions such as adding, pausing, seeking or skipping; reactions show who sent them, and three or more of the same emoji become a room-wide combo. Chat messages with YouTube links get an **Add to queue** button, the tab title counts unread messages while hidden, and keys 1–0 send reactions from an expanded palette.
- Link-preview image and invitation copy for room links, native share sheet for invites, keyboard shortcut overlay, fullscreen with reactions, ambient glow and now-playing splash.

### Changed

- Tighter synchronization: playback timestamps are stored with millisecond precision (previously whole seconds, which could leave late joiners up to a second apart), snapshots carry the server time and clients anchor them with an NTP-style clock offset instead of their receive time, paused players align to within 0.3 s, and sustained drifts above 0.5 s are corrected with a self-calibrating seek lead that compensates YouTube's buffering delay.
- Redesigned the room: the add box stays visible next to the player, queue, chat, people and activity share one tabbed panel, the player stays on screen while scrolling on phones, and diagnostics moved into the room menu.
- Fresh rooms start empty instead of cueing a demo video; the first added video starts immediately, and an empty room does not contact YouTube.
- Adding, voting and removing no longer fail when someone else plays, seeks or joins at the same moment, and are no longer blocked by other pending actions.
- Command errors now explain what happened (for example “That video is already in the queue or playing.”) and disappear on their own; removals can be undone.

### Fixed

- Role, permission and name changes now update the room interface without a reload.
- Toasts, dialogs and the mini-player are no longer misplaced while the room fades in.
- YouTube error 2 is retried once automatically, since server-validated video IDs make it transient.

## [0.12.4] - 2026-09-07

### Security

- Revoked existing room access after visibility changes, invitation removal, and friendship removal or blocking. Commands, WebSocket snapshots, room libraries, and previews now enforce current eligibility; admin roles do not bypass private or friends-only access.
- Read command capabilities inside the command transaction, preventing a concurrent permission change from being bypassed by a stale authorization check.
- Made invitation authorization and membership departure atomic with their database changes, including requests whose body arrives after an admin is demoted.
- Rejected the E2E shutdown endpoint and relaxed test limits in production configuration.
- Removed usernames, session hashes, arbitrary URL paths, and raw room identifiers from HTTP and metadata-panic logs.

### Fixed

- Recovered loads beyond a video's duration even when YouTube stays buffering at zero, without waiting for a stable playback state that never arrives.
- Prevented local iframe state and diagnostic updates from retriggering authoritative synchronization and creating seek/buffering feedback loops.
- Kept automatically scrolled controls below the sticky header and removed global smooth scrolling that could move controls during a click.
- Kept the explicit **Autoplay blocked — play with sound** action visible when YouTube remains unstarted past the startup watchdog, instead of replacing it with a retry error.
- Built each room snapshot in one read transaction so concurrent commands cannot mix room, playback, queue, and permission revisions.
- Preserved the former owner's private-room invitation when ownership transfer retains their admin role.
- Rejected account-only room visibility for anonymous owners so they cannot lock themselves out of their room.

### Changed

- Disabled Playwright retries in CI and split long independent lifecycle scenarios without removing assertions or raising timeouts.
- Recorded the repository, security, playback, browser, and container audit in `docs/audit-2026-09-07.md`.

## [0.12.3] - 2026-09-07

### Changed

- Removed two YouTube presets that no longer permit embedded playback. Fresh rooms and Quick Add now use only the three videos verified in the real embedded player before release.

### Fixed

- Personalized queue-vote state for every WebSocket recipient, including snapshots broadcast after another viewer votes or background metadata enrichment completes.
- Immediately restored the authoritative play, pause, seek, or playback-rate state when a native player command failed instead of leaving one viewer locally diverged.
- Removed stale autoplay prompts when shared playback pauses or ends, and prevented an obsolete prompt from starting locally paused media.
- Made **Reload player** recover after a failed YouTube API request by removing the failed script and installing a clean callback and script on retry.
- Turned cross-tab end-report suppression into an expiring lease so another tab advances the queue if the first reporting tab closes mid-request.
- Kept mobile player-error controls inside the 16:9 surface, made the overlay opaque, and moved error notices above the bottom navigation.
- Added accurate expanded-state semantics to room settings and assertive announcements for action errors.

## [0.12.2] - 2026-09-06

### Changed

- Removed KoalaParty's muted-autoplay fallback. Queue transitions now retry only with sound; when the browser itself blocks autoplay, the player requests an explicit sound-preserving play gesture instead of muting media.

### Fixed

- Fixed queued videos sometimes remaining stopped when YouTube briefly retained the previous video's `ENDED` state during the media handoff.
- Stopped room reloads at an already-finished server position from seeking between the end and the first second; the client now submits one validated terminal report and advances the queue.
- Added deterministic end-to-next-video coverage that keeps the old iframe state at `ENDED`, plus the real two-video isolated-browser release gate.

## [0.12.1] - 2026-09-06

### Changed

- Made the isolated real-YouTube desktop, mobile, theater, mini-player, fullscreen, synchronization, and natural-end smoke test a mandatory pre-tag release gate.

### Fixed

- Restored the real YouTube iframe to the full 16:9 player surface after the dedicated third-party mount introduced in 0.12.0 left it at the browser's 150-pixel default height.
- Made the mini-player genuinely viewport-fixed after the room reveal animation and kept it clear of the mobile bottom navigation and safe area.
- Added browser regressions that compare the player, mount, and iframe geometry and reject clipped or navigation-overlapping mini-player layouts.

## [0.12.0] - 2026-09-04

### Added

- Added Media Session controls, keyboard playback shortcuts, manual resynchronization, downloadable local diagnostics, queue search, and an up-next preview.
- Added Chromium, Firefox, and WebKit end-to-end coverage for terminal playback, fullscreen teardown, offline and page-suspend recovery, diagnostics, and responsive platform artwork.

### Changed

- Reduced hidden-tab polling, added jittered reconnect backoff, compressed WebSocket snapshots, and validated personalized fan-out at the 100-viewer room limit.
- Updated the supported Go toolchain and release images to Go 1.26.8.

### Fixed

- Prevented ended YouTube playback from restarting after fullscreen exit and ensured an inactive player's iframe is destroyed when shared playback becomes empty.
- Made end-of-video advancement a permission-checked, media- and playback-revision-bound server command with plausible terminal-state validation and duplicate-client protection.
- Preserved native forward and backward seeks across YouTube buffering instead of snapping the viewer back to the previous shared position.
- Hardened player callback, retry, delayed-seek, reconnect, offline, visibility, and back-forward-cache races.
- Restored the koala avatar for legacy `Koala NNN` identities without mutating their persistent names, and loaded small local platform icons consistently in WebKit.

## [0.11.7] - 2026-08-13

### Fixed

- Replaced retired live-stream examples with stable, embeddable YouTube videos so fresh rooms do not start with unavailable recordings.

## [0.11.6] - 2026-08-13

### Fixed

- Fixed the room playback-speed selector rendering at full player width and added an end-to-end layout regression check.

## [0.11.5] - 2026-08-13

### Fixed

- Prevented absolute YouTube live-stream timelines from being compared with room-relative VOD positions and repeatedly sought back to `0:00`.

## [0.11.4] - 2026-08-13

### Fixed

- Prevented transient YouTube buffering and media-replacement timeline resets from being broadcast as local seeks that restart every client at `0:00`.

## [0.11.3] - 2026-08-12

### Fixed

- Added a repository line-ending rule for Go sources so `gofmt` remains clean in both local Windows and Linux CI checkouts.

## [0.11.2] - 2026-08-12

### Added

- Added request-correlated structured server logs, runtime counters, and an admin metrics view for diagnosing failed HTTP, WebSocket, and command flows.
- Added bounded local playback diagnostics with copyable event timelines for browser, network, YouTube API, autoplay, and synchronization failures.
- Added idempotent command request IDs and a receipt migration so retries cannot duplicate queue or playback mutations.

### Fixed

- Recovered video startup after transient YouTube API, iframe, autoplay, visibility, or network failures with guarded retries, mute fallback, watchdogs, and explicit retry controls.
- Prevented stale player callbacks and duplicate client retries from changing the current media or advancing the shared queue.
- Added a deterministic E2E server shutdown path and direct binary startup so the complete browser suite exits cleanly on Windows.

## [0.11.1] - 2026-08-01

### Fixed

- Prevented failed, initializing, or replaced YouTube embeds from emitting a false end-of-video event and automatically consuming the shared queue.
- Kept player anchors stable across unrelated queue, title, participant, SponsorBlock, and activity snapshots instead of repeatedly restarting playback and suppressing real controls.
- Isolated play, pause, seek, and playback-rate concurrency with the playback revision; automatic queue advances are now bound to the media that actually ended.
- Cleared transient YouTube error overlays after playback recovers, reset per-video autoplay and duration state, and normalized continuous-live-stream pseudo durations.
- Made the broken-video skip discard unavailable media even when queue looping is enabled.

### Changed

- Accepted YouTube Music, Shorts, and privacy-enhanced embed URLs while rejecting lookalike non-YouTube domains.

## [0.11.0] - 2026-07-28

### Security

- Bound session creation to trusted origins, same-site Fetch Metadata, and JSON requests; production sessions now use a `__Host-` cookie.
- Prevented permanent browser identity secrets from recreating account sessions after logout, revocation, or expiry. Restoring a linked account now requires its password.
- Equalized failed-login password hashing to remove the username timing oracle and made logout report database failures instead of silently retaining sessions.
- Restricted WebSocket connections per identity, session, and client IP; added aggregate command/reaction limits and bounded per-client write queues that disconnect slow consumers.
- Tightened the Content Security Policy to same-origin WebSocket connections and bounded SponsorBlock segment timestamps.

### Changed

- Room capacity now counts 100 active identities instead of historical membership rows, preventing permanent room lockout after a popular event.
- Split login and anonymous identity rate limits, serialized admin setting commits with runtime updates, and added race tests to CI and release gates.
- Added immutable caching for fingerprinted assets, no-cache HTML delivery, and an optimized 64px favicon.
- Made room creation the primary landing-page action while keeping public discovery secondary.
- Clarified YouTube data processing and the absence of KoalaParty analytics rather than making an absolute no-tracking claim.

### Fixed

- Room previews now advance playing positions at the synchronized playback rate.
- Confirmation dialogs now trap and restore focus; room/admin tabs support ARIA relationships and keyboard navigation.
- Playback progress no longer exposes an invalid zero ARIA maximum, active navigation uses `aria-current`, and the global error boundary no longer displays raw exceptions.
- Increased the Playwright server startup allowance for clean builds and added regression coverage for session bootstrap, linked-device reauthentication, room/connection limits, slow clients, concurrent settings, cache headers, SponsorBlock bounds, and playback-rate previews.
- Updated release image examples, supported-version documentation, automatic YouTube-loading test documentation, and privacy wording.

## [0.10.1] - 2026-07-26

### Added

- The release workflow now creates the GitHub Release for each tag automatically from the matching `CHANGELOG.md` section, so publishing no longer requires a manual step.
- Public rooms now expose an in-room report form with reason selection, duplicate-submit protection, confirmation feedback, and metadata that matches the admin moderation view.

### Changed

- Corrected the release and deployment docs to match the actual pipeline: it publishes the multi-architecture container image with an SBOM, provenance, a build attestation, and a GitHub Release — not the deployment bundles or checksum files the docs previously described.
- Reduced room snapshot work from per-member permission and presence lookups to one permission query and one in-memory presence pass.
- Added explicit capacity limits of 100 members and 100 queued videos per room, plus rate limits for room creation, registration, reports, and WebSocket commands.

### Fixed

- Revoked, expired, logged-out, and password-invalidated sessions now close their active WebSockets; sockets also use ping/pong deadlines and revalidate the session before every command.
- Environment-configured dynamic settings now remain authoritative over persisted admin settings, and the admin UI identifies and locks those fields.
- Fixed high-speed playback being mistaken for a manual seek by scaling natural timeline movement with the current playback rate.
- Coalesced concurrent SponsorBlock cache misses so a cold video causes one upstream request instead of a request stampede.
- Recovered automatically from expired API sessions and WebSocket reconnects instead of retrying with stale credentials.
- Corrected activity labels for permission, shuffle, queue-loop, and unban events.
- Kept admin panels usable when one endpoint fails, and added missing empty/error states for admin data and account sessions.
- Updated the vulnerable transitive `brace-expansion` dependency; `npm audit --audit-level=high` now reports zero vulnerabilities.

## [0.10.0] - 2026-07-23

### Added

- SponsorBlock support: rooms can automatically skip sponsor, self-promotion, intro, outro, and interaction-reminder segments, synchronized for everyone at once. Owners/admins toggle it per room. Segments are fetched server-side via SponsorBlock's privacy-preserving hash-prefix endpoint (the full video ID and viewer IP are never sent), cached, and gated by `KOALAPARTY_SPONSORBLOCK`. Segment data is CC BY-NC-SA 4.0 and attributed in-app.
- Synced playback speed: changing the video speed (0.25×–2×) applies to everyone in the room and stays in sync, with the elapsed-time position extrapolation scaled by the rate on both server and client. A new video always resets to 1×.
- Theater mode is now remembered per device across reloads.
- Auto-captions are no longer forced on and are hidden by default where possible; viewers can still enable them with the player's CC button. Whether captions appear otherwise depends on each viewer's own YouTube caption preference, which cannot be overridden.

### Fixed

- Fixed videos not starting for everyone in a room until a manual reload: a viewer whose browser blocked autoplay-with-sound was reported as paused and, if they held playback control, relayed a phantom pause to the whole room. Player state changes caused by our own programmatic control (loading, muted-autoplay fallback, correcting seeks, requested play) are now guarded and never forwarded.
- The player guard window can no longer be shortened by a later short guard (e.g. the muted-autoplay fallback), so the full video-load window stays protected.
- Suppressed the spurious "Room state changed" error toast shown to other controllers when a video ends and several clients auto-advance the queue at once.

## [0.9.2] - 2026-07-23

### Fixed

- Resolved session expiration handling, rate limiter lock contention, null guards, and WebSocket timer leaks.
- Polished queue synchronization, local room storage, and legal/privacy page layouts.

## [0.9.1] - 2026-07-22

## [0.9.0] - 2026-07-21

### Added

- Added up to five recently visited rooms to the start page for quick return without creating another room. The browser-local list works without an account and supports removing individual entries.
- Added ephemeral emoji reactions, a floating in-app mini-player, live synchronization diagnostics, and server-backed recent-room previews.
- Added queue duplicate detection, voting, shuffle, looping, and a 20-item recently played history.

### Changed

- Modernized the responsive interface with a compact-on-scroll glass header, mobile bottom navigation, fluid layouts, richer motion, and more tactile cards and controls.

### Fixed

- Removed a data race between live session-TTL updates and concurrent session creation.
- Prevented client-supplied fallback titles from overwriting shared YouTube metadata across rooms, and broadcast trusted metadata updates to every affected active room.
- Counted display-name limits by Unicode characters consistently in the browser and server.
- Released the WebSocket hub lock before the admin statistics endpoint queries SQLite.

## [0.8.0] - 2026-07-20

### Added

- Color designs: pick a palette (Eucalyptus, Ocean, Amber, Grape or Rose) from the new dropdown in the header. It is independent of the light/dark/system theme — each design has its own light and dark variant — and your choice persists across sessions.
- When another participant presses play, the video now starts for everyone immediately. Browsers block autoplay with sound until you interact with the page, so passive viewers now start playback muted automatically (in sync with everyone) and get a one-tap "Muted — tap for sound" button, instead of sitting on a paused video until they click.

### Changed

- Moved the theater-mode toggle out of the controls panel to a row directly under the player, next to the seek bar, so it is easier to find and reach.

## [0.7.0] - 2026-07-20

### Changed

- Switched the interface typeface to Inter throughout (self-hosted) for a cleaner, more neutral look; removed the previous display font.
- Removed the click-to-consent "Start watching" gate. Since a room now always has a video cued, the embedded YouTube player loads as soon as you open a room, with a small persistent notice next to it and in the privacy policy. Self-hosters should note this changes the privacy posture: YouTube's privacy-enhanced player is loaded on room entry rather than after an explicit click.

## [0.6.0] - 2026-07-19

### Added

- A freshly created room now starts with a random one of the quick-add videos already cued, so the player is never a blank "add a video" screen — just press play. The real title is filled in automatically in the background.

### Changed

- Participant avatars now use the emoji from a member's generated name as a little profile picture, and the name is shown without the emoji prefix (e.g. a "🦭" avatar next to "Sleepy Seal", instead of a broken initial). Custom names still fall back to an initial.

## [0.5.3] - 2026-07-19

### Fixed

- Entering a room no longer dead-ends on a transient failure. A brief `502 Bad Gateway` or network blip — e.g. while the server is restarting or during a deploy — now shows a "Reconnecting to the room…" state and retries automatically, recovering on its own once the server is back, instead of the old "Couldn't enter this room" screen that required a manual reload. Genuine access errors (private room, ban, unknown room) still surface immediately.

## [0.5.2] - 2026-07-19

### Changed

- YouTube consent is remembered: you confirm once and afterwards any room loads the player automatically, instead of clicking "Start watching" on every visit. The privacy gate still applies on the first ever visit and returns if you clear browser storage.

### Fixed

- The "Start watching" and "Play from queue" buttons no longer flee from the cursor on hover — the global hover-lift was overriding their centering transform and knocking them out of place.
- Removed the unfinished-looking "Chat · Later" placeholder from the activity panel; the header is now a clean "Activity".
- Navigation labels no longer wrap onto two lines on narrow screens.

## [0.5.1] - 2026-07-19

### Fixed

- Critical: the server could crash — returning `502 Bad Gateway` for everyone trying to join a room — if the background title-enrichment goroutine introduced in 0.5.0 panicked. An unrecovered panic in a goroutine takes down the whole Go process; the goroutine now recovers (and logs) instead of crashing the server.
- Generated names pair each animal with its own matching emoji (e.g. "🐳 Gentle Whale", "🦉 Sunny Owl", "🦈 Snug Shark"). Previously the emoji and animal were chosen independently, so you could end up as a "Kangaroo" with a butterfly emoji.

### Added

- The running app version is shown in the footer next to the GitHub link, linking to the matching release.
- Online presence: the participants panel shows how many people are currently online, with a live status dot on each avatar.

## [0.5.0] - 2026-07-18

### Fixed

- Adding a video is now instant. The video is queued immediately with a placeholder title while the real YouTube title is fetched in the background and filled in a moment later. Previously the add request blocked on the title lookup (up to several seconds), which could make adding feel like the app had frozen — especially when the server's outbound connection to YouTube was slow or unavailable.
- Anonymous identities now work over plain-HTTP LAN addresses. `crypto.randomUUID()` only exists in secure contexts, so opening a self-hosted instance over `http://<lan-ip>` previously threw when creating an identity or sending a command; a `getRandomValues`-based UUID fallback now handles those origins.
- Added a global error boundary: an unexpected client-side error now shows a recoverable message instead of a blank page.

### Added

- Theater mode: a toggle enlarges the player to the full content width and moves the queue/people/activity panel below it, like YouTube's theater view.

### Changed

- Redesigned the theme switcher into an on-brand segmented control with sun / moon / monitor icons instead of a plain dropdown.
- Renamed the landing "Start a living room" card to "Jump into a room" and refreshed its copy.

## [0.4.1] - 2026-07-18

### Changed

- Much greater variety in generated names: anonymous display names and room labels now draw from a shared pool of emoji, adjectives, and ~30 animals (over 25,000 combinations) instead of everyone being "Koala" — e.g. "🦋 Cheerful Kangaroo", "🦊 Calm Koala". Display names stay within the server's length limit.

## [0.4.0] - 2026-07-18

### Added

- A synchronized playback progress bar under the player with elapsed/total time, visible to everyone in the room (even before pressing "Start watching") and reflecting the shared position live.
- Consistent [Phosphor](https://phosphoricons.com/) icons across navigation, room controls, queue actions, status toasts, player states, and the landing page (the playful quick-add emoji are kept).
- Space Grotesk display typeface for headings, self-hosted (no third-party font requests) and bundled with its SIL Open Font License.
- Open Graph and Twitter Card metadata plus light/dark `theme-color`, so shared links render with a proper title and description.

### Changed

- Motion pass, all respecting `prefers-reduced-motion`: status toasts slide in, the confirm dialog fades and scales, queue reordering animates items into place, buttons lift subtly on hover, and the landing hero has a slow ambient glow.

### Fixed

- Seeking now propagates immediately. The player watches for a discontinuity in its own timeline, so a scrub is detected even while the player briefly buffers — previously the seek was swallowed during buffering and only took effect after the next play/pause.
- Playback stays far tighter in sync. The live position is now anchored to the last confirmed playback change and extrapolated from there, instead of being re-based to "now" on every unrelated snapshot (which collapsed the expected position backwards and caused several seconds of drift).
- Followers are continuously realigned. The player periodically corrects drift toward the server's expected position (silently, without re-broadcasting), keeping participants within a small tolerance instead of drifting 3–4 seconds apart.
- The member management menu (make admin, kick, ban) is no longer clipped by the surrounding scroll panels; it renders as a fixed popover above other content.

### Added

- The invite link is copied to your clipboard automatically when you create a room, with a confirmation shown in the new room.
- Queue items can be reordered with up/down buttons, so reordering now works on touch devices and by keyboard in addition to drag-and-drop.
- A "Skip this video" button appears when a video cannot be played or embedded, so an unplayable video no longer blocks the room.

### Changed

- Kick, ban, leave, delete, and ownership-transfer confirmations now use an in-app themed dialog (Escape or the backdrop cancels) instead of the browser's native prompt.
- Status messages are colour-coded for success and error states.
- Added a bundled `favicon.ico` (silencing the previous 404), a loading spinner for the "Joining room…" state, a queue-aware idle-player message, and debounced player seek commands.

## [0.3.0] - 2026-07-18

### Fixed

- Playback now stays in sync when the viewer uses the video's own controls: play, pause, and seek performed directly in the YouTube player are broadcast to every participant and recorded in the activity feed. Previously only the in-app buttons synchronized, so scrubbing or pausing inside the player was invisible to others.
- Live synchronization during local `npm run dev`: the Vite dev proxy now forwards WebSocket connections, so rooms no longer sit on a permanent "Reconnecting" state in development.

### Added

- Real YouTube video titles, resolved server-side through YouTube's public oEmbed endpoint when a video is queued and shown in the queue, now-playing, and activity feed. Configurable with `KOALAPARTY_YOUTUBE_METADATA` (default `true`); set to `false` for zero outbound calls, which falls back to the video ID.
- One-click "Play from queue" control on the idle player to start the queue without hunting for the skip button.
- `HEALTHCHECK` in the Docker image using the built-in `healthcheck` subcommand, so plain `docker run` and GHCR deployments report health without Compose.

### Changed

- Unified the landing page into a single entry point: the room field creates a fresh room when empty and joins when a code or link is present, replacing the separate create/join buttons.
- Replaced the manual "seek in seconds" field with direct scrubbing on the player's own timeline, now that seeks synchronize.
- Improved light-theme contrast for muted text and warnings to meet WCAG AA; the home and room pages score 100 for Lighthouse accessibility, best practices, and SEO.
- `/api/me` now returns `204 No Content` instead of `401` for anonymous first-time visitors, removing a spurious browser-console error.
- Documented the server-side oEmbed title lookup in the privacy policy and notes, and corrected the release description in the README.

## [0.2.7] - 2026-07-18

### Added

- Web-based Admin Console (`/admin`) to view stats (online users, registered users, active rooms) and manage reports.
- Database-backed dynamic settings editor for configuration variables.
- One-click "Quick-Add Presets" and "Paste from Clipboard" helpers in the room queue UI.

## [0.2.1] - 2026-07-18

### Changed

- Upgraded Docker build base image to Node.js 26-alpine.
- Upgraded GitHub Actions softprops/action-gh-release to 3d0d9888cb7fd7b750713d6e236d1fcb99157228.

## [0.2.0] - 2026-07-17

### Added

- Full operator, hosting, retention, third-party, GDPR-rights, copyright, and self-hosting notices on dedicated privacy and imprint pages.
- Responsive KoalaSync cross-promotion with locally bundled Netflix, YouTube, Twitch, Prime Video, Disney+, Jellyfin, and Emby marks.
- Unit and browser coverage for legal disclosures, local platform artwork, external links, and responsive rendering.
- MIT License for open-source use, modification, distribution, and self-hosting.
- Host-only operator commands for verified SQLite backups/restores, report review and delisting, room deletion, and privacy-preserving account deletion.
- Hardened pinned-image Compose example with a read-only root filesystem, dropped capabilities, resource limits, and log rotation.
- Cross-device My Rooms library for owned and joined rooms with live status, open, leave, and delete actions.
- Private-room invitation management with account lookup, listing, and revocation.
- Account self-service for display names, password changes, active-session review/revocation, logout, and verified account deletion.
- Room settings for visibility, invitations, ownership transfer, leaving, and permanent room closure.
- Backend integration and multi-account browser coverage for the complete room and account management lifecycle.

### Changed

- YouTube playback now presents an explicit third-party consent notice before loading the privacy-enhanced player.
- The footer links directly to Privacy, Imprint, GitHub, and the KoalaSync landing page.
- YouTube thumbnails no longer contact third-party hosts before explicit playback consent.
- Public room discovery is opt-in and disabled by default for early-beta deployments.
- Production mode now rejects insecure cookies, non-HTTPS origins, malformed durations, booleans, proxy networks, and retention values instead of silently accepting unsafe fallbacks.
- Official deployment examples now use `party.koalastuff.net` and the shared external `caddy_net` convention used by the other Koala services.

### Fixed

- Crawlers now receive a valid local `robots.txt` instead of the application fallback document.
- Rate limits now identify clients through forwarding headers only when the immediate peer is an explicitly trusted proxy, preventing global throttling behind Caddy and header spoofing from untrusted peers.
- WebSocket broadcasts now personalize the snapshot identity per connected client, preventing another participant's join or command from temporarily changing the local UI role.

## [0.1.0] - 2026-07-17

### Added

- Privacy-first shared YouTube rooms with synchronized play, pause, seek, queue, and skip controls.
- Persistent anonymous browser identities plus optional username/password accounts and friend relationships.
- Owner, admin, member, per-capability permission, kick, ban, visibility, activity, and public-discovery flows.
- Static SvelteKit interface with system, light, and dark themes; responsive desktop and mobile layouts; accessible empty, loading, error, and connection states.
- Go REST and WebSocket server backed by SQLite WAL, embedded versioned migrations, retention, room cleanup, health, readiness, and build-information endpoints.
- Multi-stage non-root Docker image, local Compose stack, GHCR deployment Compose file, and Caddy example.
- Unit, integration, race, browser, build, formatting, lint, dependency-audit, Docker, and release-metadata checks.
- Tag-triggered multi-architecture GHCR publishing with SBOM, provenance, attestation, deployment bundles, checksums, and GitHub Releases.

### Fixed

- Room-wide optimistic revision checks now prevent competing tabs or clients from applying stale queue, moderation, visibility, and playback commands.
- Repeated snapshots no longer create duplicate join events, and multiple tabs no longer produce premature disconnect activity.
- Registration, friendship, room-join, migration, command-payload, queue, WebSocket, storage, and YouTube-player edge cases now fail safely.
- Mobile navigation, horizontal overflow, duplicate submissions, clipboard failures, stale drag state, YouTube loading timeouts, unavailable videos, and paused-video autoplay were hardened.

### Security and privacy

- Anonymous secrets and account passwords use Argon2id-backed server authentication; session tokens are stored as hashes in HttpOnly SameSite cookies.
- State-changing HTTP requests require CSRF tokens; WebSockets validate trusted origins before joining rooms.
- Server-side authorization is deny-by-default, with owner protection and transactional moderation changes.
- Restrictive CSP, framing, referrer, MIME, and browser-permission headers are enabled.
- No analytics, advertising, fingerprinting, third-party fonts, or tracking scripts are included.

### Known limitations

- YouTube playback depends on the external privacy-enhanced embed API after explicit user consent.
- Password recovery, MFA, passkeys, and anonymous identity recovery are not available yet.
- SQLite and the in-memory WebSocket hub target a single application instance; operators must perform WAL-aware backups.
- Public-room moderation reports require operator-side review tooling outside the current UI.
- The v0.1.0 release tag predates the MIT license added on the main branch.
