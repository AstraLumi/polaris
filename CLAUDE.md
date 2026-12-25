# Polaris: notes for Claude Code

Self-hosted campaign/character tracker. Go 1.26+ backend (standard library
`net/http`, SQLite via `modernc.org/sqlite`) that embeds the built Vue 3 + Vite
frontend. One SQLite database and one uploads folder per story. See
`README.md` for running it and `docs/DEVELOPMENT.md` for architecture notes.

## Commands

    cd backend  && go vet ./... && go test -count=1 ./...
    cd frontend && npm ci && npm run build
    cd frontend && npm test                     # every tests/*.test.mjs and the translation check

`npm test` finds the tests by name, so a new `tests/<name>.test.mjs` is run
without being listed anywhere; `node tests/run.mjs markdown editor` runs
only the files whose names contain those words, and one file runs on its
own with `node frontend/tests/<name>.test.mjs`. The translation check
(`tests/i18n.check.mjs`) must report nothing missing.

Run all of these before committing.

To see what gets slow on a long story (3,000 characters, 10,000 events,
1,000 chapters, made in a few seconds), time every read on one:

    cd backend && POLARIS_AUDIT=1 go test -count=1 -run TestAudit -v .

A read at the top of that list is missing an index (they live in
`backend/indexes.go`, each with the lookup it is for) or asks the database
once per row of a list (read the whole table once instead, as
`loadCardBuild` and `eventExtras` do).

To see the Solar system's 3D view without a screen (headless Edge, a
throwaway story, never real data), take screenshots and look at them:

    node frontend/tests/visual/shots.mjs --views angle,side,Giant [--days 60 --gravity --star black_hole]

Options are listed at the top of the script; the pictures land in
`frontend/tests/visual/out/` (ignored by git). The camera views come from
`window.__solarScene` / `window.__solarPage`, defined only on the dev
server. The map's continents and climate layers have their own script,
on a rough Earth (`frontend/tests/earthLike.mjs`):

    node frontend/tests/visual/climateShots.mjs --layers continents,wind,temperature [--month 7 --flat]
 `backend/static/` is build output (only
`.gitkeep` is tracked); the tests do not need it.

## Rules that are easy to break

- **Database changes are forward-only migrations** in `backend/db.go`
  (`currentSchemaVersion`, `ensureSchema`, `canMigrate`). Never edit an old
  migration. Add a new one, add it to the fresh-schema path, and add a test
  (see `TestMigrationAddsGearTables`). Bump the version. Tests that roll a
  fresh database back to an older schema undo the newest one first with
  `rollBackSchema16` (`backend/schema16_test.go`); a new schema needs its own
  undo step there, or those tests fail with "duplicate column". Before
  2.0.1 foreign keys were enforced on one pooled connection only, so real
  databases hold rows whose parent is gone: a migration that copies rows
  into a table with a foreign key must skip those (`TestMigrationsSkipLeftoverRows`). A new wiki
  article kind gets its delete trigger in its own migration
  (`wikiTriggerSQL`); the schema-13 migration's list is frozen. A kind
  whose table is created after the wiki's in the fresh schema sets
  `OwnTrigger` and makes its trigger in that table's migration.
- **Every new table must be classified** in `backend/storyassets.go`: either
  `assetTables` (copied with "copy Character Assets") or `storyOnlyTables`.
  `TestEveryTableIsClassified` fails until you do. List image/icon columns in
  `fileCols`.
- **Translations:** the English text is the key. Use `t('…')` in scripts,
  `$t('…')` in templates and `tr('…')` for static lists. Every new string needs
  an entry in all three catalogs in `frontend/src/locales/` (`pt-BR.js`,
  `es-ES.js`; `es-419.js` inherits `es-ES.js` and only overrides words that
  differ). Placeholders such as `{name}` must match. `i18n.check.mjs` fails on
  gaps. Only the interface is translated, never user content. A catalog
  is fetched only when its language is in use (`i18n.js`), and pages other
  than Home and the story picker are fetched when first opened
  (`router.js`): import neither statically, or the main script grows back.
- **Wiki links are stored by id:** `[[type#id]]` (shows the current name)
  or `[[type#id|text]]` (schema 42). The typed `[[Name]]`, `[[Name|text]]`,
  `[[type:Name]]` stay valid input: every handler that saves Markdown text
  turns them into ids with `normalizeWikiLinks` (`backend/wikilinks.go`;
  the columns are `wikiLinkColumns`), and a text editor shows them by name
  again with `linksForEditing` (`frontend/src/wikiLinks.js`), so an
  unchanged save gives back the same bytes. The columns: the wiki's own
  text and chapter notes, and (schema 43, `itemLinkColumns`) the items'
  own texts the wiki shows from their pages: a version's description, bio
  and speech mannerisms, and the description of a location, faction,
  event, spell, gear and creature. Their handlers call `storeLinksByID`;
  their forms fill the field through `linkField` / `loadLinksByName`
  (`frontend/src/linkNames.js`, which loads the article list's names).
  **Never print a text that can hold links raw:** outside the wiki's
  Markdown it goes through `linkText` (`linksAsText`: a link's text, else
  the current name), in every row, card, hover and tooltip. New text that
  holds links (the coming chapter text) goes in `wikiLinkColumns` with a
  migration, is normalised on save and shown by name in its editor.
  Parsing, resolving, plain text and code-skipping exist in Go and JS:
  change both, and keep `frontend/tests/wikiLinks.fixtures.json` (read by
  `wikilinks_test.go` and `markdown.test.mjs`) passing. "Copy Character
  Assets" keeps ids, so a copied table's link columns are in its
  `linkCols`, and `linksForCopy` turns links to anything not copied back
  into `[[type:Name]]` (`TestCopiedLinkColumnsAreRelinked`).
- **Built-in icons live in two places that must match:**
  `frontend/src/builtinIcons.js` and the allowlists in `backend/icons.go`.
- **Stats:** each story defines its own stats and formulas (`stat_defs`,
  `stat_settings`; `backend/statsystem.go`, edited in Settings → Stats).
  Nothing in the code may assume a stat key exists: the sheet, bonus forms,
  compare page and card all read the stat system (`frontend/src/stats.js`).
  The five categories are fixed and keep their behaviour (primary = points,
  base = per-level bonuses from assets, gear always flat). Formulas are text
  parsed by `backend/statformula.go`; `frontend/src/formulaBlocks.js` reads
  the same syntax as blocks, so change both together. `defaultStatSystem()`
  must keep giving the pre-2.0 numbers (`TestDefaultStatSystemMatchesTheOldFormulas`).
  Typed numbers (points and [base]) live in `character_special_bases` by key.
- **Uploads:** handlers emit `/uploads/<file>`; a rewriter turns that into
  `/uploads/s/<story-id>/<file>`. Uploaded files are served sandboxed with
  `nosniff`. Do not weaken that.
- **The browser guard** (`backend/security.go`): every request that
  changes something is refused when it comes from another site
  (`Sec-Fetch-Site`, else `Origin`), so nothing may change data on a `GET`.
  The page's Content-Security-Policy (`pagePolicy`) lets scripts come only
  from Polaris; an inline script in `index.html` is allowed by its hash
  automatically, but a new outside address (fonts, pictures, a fetch) must
  be added there. Form uploads are capped before they are parsed
  (`parsePictureForm`). A request addressed to a name that is neither
  safe by itself (`safeName`: localhost, an IP, a name without a dot) nor
  in `ALLOWED_HOSTS` is refused with a page saying what to write; the
  tests run with `example.com` listed (`TestMain`). Do not weaken these.
- **The API** (`docs/API.md`; `backend/apiserver.go`, `apikeys.go`,
  `apimcp.go`) is a second listener (`API_PORT`) meant to face the
  internet: no request without a key, none from a browser, no web pages.
  It reaches a story's routes through `apiServer.forward` (key's stories,
  read-only keys, the log, the copy before the first change of the day);
  a tool must call through `call`/`callJSON`, never a handler or the
  database directly. Keys are made only on the app's port
  (`/api/api-access`): never register that, story management or the
  libraries on the API's mux. A new story route is reachable there by
  itself and listed by `api_guide` (`registerStoryRoutes`); give it a
  note in `apiRouteNotes` when an LLM would need its fields.
- **The container runs Polaris as the `polaris` user** (10001), never
  root: `docker/entrypoint.sh` starts as root only to hand the volumes
  over, which is why `docker-compose.yml` adds back `CHOWN`, `SETUID`
  and `SETGID`. Anything new the server writes must be under `DATA_DIR`
  or `UPLOADS_DIR`; the rest of the container is read-only.
- **Themes** are blocks of colour variables in `style.css`, listed in
  `theme.js`; one of them (Daylight) is light. Every colour in a style
  comes from a variable: a faint highlight is `rgba(var(--wash), 0.05)`,
  never `rgba(255, 255, 255, …)`, which is invisible on the light theme.
  "Follow this device" picks Daylight or Polaris; `index.html`'s first
  script knows the same two names (keep them equal).
- **Asking "are you sure?"** is `askConfirm` / `confirmDiscard`
  (`confirm.js`, one dialog shown by `App.vue`), never the browser's
  `confirm()`.
- Dates are `DD-MM-YYYY`, there is no year 0. They are typed in one box
  (`components/DateField.vue`): digits are typed and shown left to right
  but read from the right, the last four being the year (`dateDigits.js`);
  a year alone is emitted as just the year. Its calendar button opens a
  month of the story's calendar with the seasons tinted in their colours.
  On screen a date reads one way everywhere: `fullDate` ("15/03/1054", a
  year alone as the year, no leading zeros) and `shortDate` ("1054 Q2")
  in `calendar.js`, built on `storyDates.js`; a year before 1 gets a real
  minus or the story's era names (Settings → Calendar, `year_before` /
  `year_after`). A month can have a name (`month_names`, a list that may
  run past the year so names survive a shorter year): its dates read
  "15 Frostfall 1054", and pickers and titles use `monthLabel`. Never
  print a stored date raw.
- **The map is 2D only or a planet** (`map_mode`, `backend/planetmap.go`).
  The 2D tables (`location_hexes`, `locations.q/r`, `creature_hexes`) and
  the planet's (`planet_cells`, `locations.cell`, `creature_cells`) are kept
  side by side; anything that reads positions must ask `mapMode`/`spaceOf`
  (`backend/positions.go`) which one counts. The planet's grid and the map
  projections exist twice, in Go (`planetgrid.go`, `projection.go`) and JS
  (`planetGrid.js`, `projection.js`): change both, and keep the shared
  fixtures in their tests equal. The planet's layers (tectonic plates,
  continents, ocean depths: `map_features`/`feature_cells`,
  `backend/planetlayers.go`, `planetLayers.js`) are planet-only, one
  feature per layer per cell; each hex can also carry a biome
  (`cell_biomes`: what covers it) and, apart from it, a terrain
  (`cell_relief`: hills, plateau, mountains, with an optional ground
  height), so a plateau can be forested. Biome and terrain keys exist
  twice, `frontend/src/biomes.js` (`BIOME_GROUPS`, `LANDFORMS`) and
  `biomeKeys`/`reliefKeys` in `planetlayers.go`: change both. All of it must be resampled with everything else when the hex
  size changes (`resampleLayers`).
- **The climate** (winds, ocean currents, temperature, rain, Köppen types)
  is derived, never stored: `frontend/src/climateModel.js` works it out
  from land, biomes, heights, tilt, day length and the star
  (`planetClimate.js` gathers those, runs it in `climate.worker.js` and
  reads it on the hexes). Keep it a pure module with no drawing; its
  constants are calibrated against the rough Earth in
  `frontend/tests/earthLike.mjs` (`climateModel.test.mjs` checks the
  patterns an atlas shows). High ground steers the winds
  (`steerByTerrain`: along ranges, through passes, calm in the lee), read
  from each climate cell's ridges, not its mean height, so thin ranges
  count (a walled test planet checks it). Feedbacks between rounds: the
  air's water keeps heat in (dry air lets it go), heavy rain lowers the
  pressure, lee slopes warm (foehn), freezing high slopes pour katabatic
  winds, volcanic biomes give ground heat (`heat` in `biomes.js`). Arrows: paths in `flowLines.js`, meshes in
  `three/flowArrows.js`.
- **Light and heat are separate** (`frontend/src/lighting.js`): ask it,
  not the star, for what lights a body (directional from the star, even
  from an enclosing shell) and what warms it (the star's heat gets out of
  a Dyson sphere; light doesn't). The climate uses heat, the drawing
  light. The system can sit inside a shell that is its sky (a switch,
  `enclosed` from `GET /api/solar`, made into an enclosure by
  `enclosureFor`): even light on the main planet's day and night, only
  the painted stars' light at night; moons then have no phases
  (`moonlightOf`). A moon can shine on its own (`glows`, schema 41):
  bright as a full moon whatever lights it (`MOON_GLOW`).
- **The sky view** (`SkyView.vue`, "Sky from this hex" on the planet map):
  time and frames in `skyFrames.js` (day 0 = 01-01-0001, axis from the
  solstice rule shared with the climate, sidereal spin, the sky picture
  fixed to the stars at day 0), stars found in the sky picture by
  `starCatalog.js`, drawing in `three/skyShaders.js`. Positions are Kepler
  orbits in km, double precision; only directions and angular sizes reach
  the GPU. The eye is at the hex's centre, at its ground's height
  (`groundHeight`; the sea's surface at sea) plus a person's 1.7 m, so the
  real horizon dips below the level (`observer` from `skyAt`; the shaders'
  `uDip`). Screenshots: `climateShots.mjs --sky lon,lat --at
  DD-MM-YYYY,hour --look az,alt,fov [--human]`. three.js is only loaded with the planet
  (`MapPage.vue`, `PlanetTerritory.vue` load it lazily); keep it out of the
  main bundle.
- **The solar system** (`backend/solar.go`, the Solar system tab) keeps
  the bodies only; their physics lives in `frontend/src/orbits.js` (mass
  from size and one density per type, gravity, orbits behind a swappable
  orbit model) and the picture's squeezed scale in `solarScale.js`. Keep
  physics out of the drawing code. The main planet's size is the map's
  (`planet_km`), its tilt the map's, its day the calendar's hours per day,
  and its orbit radius follows from the calendar's year and the star's mass
  (`setMainOrbit` in `solar.go`, which repeats the few lines of physics it
  needs); none of these is stored on the body. The globe mesh and the sky are shared
  three.js modules (`src/three/`) used by the map's globe and the solar
  system; only lazily loaded pages may import them. Planets and moons other
  than the main one have painting-only maps (`body_cells`,
  `backend/bodymaps.go`, `BodyMap.vue`), opened from the Map page's planet
  switch; the main planet's map is the story's map. Planets' clouds come
  from `frontend/src/climate.js`; the main planet's through
  `mainPlanetCloudCover` (one cover per hex), the hook meant to read the
  wind, mountain, humidity and temperature maps later.
- **The sky format** (an equirectangular 2:1 picture, top above the north
  pole, middle column above longitude 0, east to the left) is defined twice:
  by `backend/cmd/skygen`, which draws the default sky
  (`frontend/public/sky/default-sky.jpg`, also the downloadable template:
  `cd backend && go run ./cmd/skygen ../frontend/public/sky/default-sky.jpg`),
  and by the sky shader in `PlanetGlobe.vue`. Change both together.
- **The height chart** (`HeightChart.vue`, `/characters/heights`) draws
  each picked version at its height with a plain outline from
  `frontend/src/bodyOutlines.js` (sex, age, build; pure, tested). A body
  type stores its outline (`outline_sex/age/build` on `body_types`,
  schema 40, `backend/bodyoutlines.go`); an empty part comes from the
  character (gender, age). The keys exist in both files: change both.
  Screenshots: `node frontend/tests/visual/heightShots.mjs [--ft]` (also
  the date picker's calendar).
- **Item pages share their navigation:** a breadcrumb trail
  (`components/Breadcrumbs.vue`; a list crumb reopens the list as it was
  left, `lastVisitOf` in `navigation.js`), the same links bar
  (`ItemLinks.vue`: Sheet · Wiki · Map · Timeline · Family tree · Graph,
  only what applies), previous/next (`Pager.vue`) and one "not found"
  panel (`NotFoundPanel.vue`, also the catch-all route). A new item page
  uses all four. Recently opened items (`recent.js`, recorded from the
  router by `recentTracker.js`) feed the search and Home; `?new=1` on a
  list page opens its add form (`quickAdd.js`).
- **Long lists are drawn a piece at a time** (`components/GrowingRows.vue`,
  `growing.js`): a list that grows with the story (events, characters, the
  wiki) draws its first rows and more as they are scrolled to; the timeline
  draws only the points near the window. A page of several lists is one
  `GrowingRows` with `cuts`, or the lists above push the page down as they
  grow. Going back returns to where a page was left (`scrollBack.js`, the
  router's `scrollBehavior`), waiting for the list to be long enough.
- **Forms and actions share their pieces:** a pop-up form guards what was
  typed against a stray click outside or Esc (`useModalGuard` in
  `navigation.js`; a full page uses `useUnsavedGuard`); a long form keeps
  its Save in reach (`.sticky-save`); picture inputs are `FilePick.vue`
  (button, file name, drop zone) rather than a bare `<input type=file>`;
  Delete and other rare actions go in a row's "…" menu (`RowMenu.vue`,
  teleported so frosted panels can't cover it).
- **The writing editor** follows `docs/EDITOR.md` (the contract for the
  routes, book settings, page types, styles and the document JSON; change
  it with the code). Storage (schema 44, `backend/editor.go`,
  `chaptertext.go`, `editorimport.go`): `book_settings` (one row per volume,
  0 = chapters without one), `chapter_texts` (the doc, a version that a
  stale save gets `409` for, words) and `chapter_text_versions` (labelled,
  or automatic every 30 minutes of writing, last 20 kept; the clock is
  `editorNow`). The doc JSON schema lives twice,
  `frontend/src/editor/schema.js` and `backend/pmdoc.go`: change both.
  Docs store pictures as `/uploads/…`, never `/uploads/s/<story>/…`.
  The client (`/write/:volume`, `views/WritePage.vue`, `components/write/`)
  keeps its logic in plain modules under `frontend/src/editor/` (commands,
  keymap, styles, page types, find, word count, autosave) with node tests;
  ProseMirror is imported only there and by the lazily loaded page, never
  by the main bundle. The built-in styles and page defaults exist twice,
  `styles.js`/`pageTypes.js` and `backend/editor.go` (the server's win when
  it sends them): change both. Page gaps while writing are decorations
  (`pagination.js` measures, `pageBreaks.js` decides; the doc is never
  changed): see "Page breaks while writing" in `docs/EDITOR.md`
  (`writeShots.mjs --only pages`). Screenshots without a server:
  `node frontend/tests/visual/writeShots.mjs` (fakes the API in memory).
  Exports (.docx, EPUB, HTML/Markdown/text) are `backend/export*.go`; the
  .docx export mirrors the import (`docx*.go`): change both, and keep
  `TestExportDocxRoundTrip` passing (a real file:
  `POLARIS_DOCX_SMOKE=… POLARIS_EXPORT_OUT=… go test -run TestExportSmoke`).
- **Cultures and the reference library:** a culture (`backend/cultures.go`,
  schema 48) has kingdoms and elements (clothing, food…) with pictures,
  tags and references. The references live in one library for every story
  (`backend/references.go`, tables in the registry like the fonts
  library, pictures in `<UPLOADS_DIR>/_references/`), so an element links
  to them by id with no foreign key (`culture_element_refs`), and a
  deleted reference just stops showing. The element kinds and reference
  kinds exist twice (`cultures.js`/`referenceLibrary.js` and the Go
  lists; `cultures.test.mjs` compares them): change both.
- **Drafts** (`backend/drafts.go`, schema 49, `/drafts`): notes (the
  writing editor's document, `DraftNote.vue` with `WriteToolbar`'s
  `lite`) and boards of cards (`DraftBoard.vue`, geometry in
  `src/drafts/board.js`). A card's body is in `wikiLinkColumns` so its
  links are stored by id, but links go one way: nothing of the wiki
  (backlinks, graph, search) may read the drafts. A kept story copies
  them for reading offline (each page's note or board, `storyCopy.js`);
  boards pinch to zoom with two fingers.
- **Markdown is Discord's syntax** everywhere outside the writing editor
  (`markdown.js`: `__underline__`, `||spoiler||`, `-# subtext`, `>>>`;
  `{ headings: 'full' }` for h1-h3, the wiki shifts them under its h2).
- Birth date, blood type and Born in belong to the character (`characters`
  columns, schema 23), not to a version; the version form edits them for
  all versions.
- Any file input must read `e.target.files[0]` *before* clearing the input
  (see `dropFile(keepInput)`), or the picker shows "No file chosen".
- **Anything that writes `chapter_texts`** must call `indexChapterText`
  in the same transaction (`backend/chapterindex.go`): "Appears in",
  a character's Lines and "Who speaks" read that index, not the docs.
  It also keeps the chapter's comments in step with its text
  (`syncChapterComments`, `backend/comments.go`, schema 46: rows per
  chapter, a `comment` mark by id in the text, plain-text bodies).
- **Reading offline** (docs/DEVELOPMENT.md, "Reading offline"): a story
  kept on a device is read from kept answers when the server can't be
  reached (`frontend/src/offline/kept.js`, through `send`). The copy asks
  every read the pages make, listed in `offline/storyCopy.js`: a new `GET`
  route goes in that list or in its `SKIPPED` (`storyCopy.test.mjs` fails
  otherwise), and a page's read must go through `send` to work offline.
  Nothing is saved offline outside the writing page. End to end:
  `node frontend/tests/visual/readOfflineShots.mjs`.
- **The Android app** (`android/`, see its `README.md`) is a web view on
  the server's own pages, nothing of the frontend is bundled: it only adds
  file picking, downloads (links with `download`, fetched by Android with
  the page's cookies, so a download must stay a plain `GET` link, not a
  blob), `window.print()`, Back and an offline screen. The server's
  address comes from the git-ignored `android/secrets.properties`. Build:
  `cd android && JAVA_HOME=<jdk17> ./gradlew assembleRelease`.

## Deployment

The server pulls from this repo. Pushing a `v*` tag makes
`.github/workflows/release.yml` publish `ghcr.io/astralumi/polaris` (X.Y.Z,
X.Y, latest; amd64 and arm64). Deploying is: release, then run the update
script on the server (`scripts/update.sh` does `git pull`, `docker compose
pull` and `up -d`; `--build` builds from the code instead, needed for changes
pushed without a release). Local configuration lives in an untracked
`.env` (see `.env.example`). Never commit `.env`, databases, uploads or
anything with personal data, and never put personal domains or network
addresses in tracked files. The repo is meant to be publishable as is.

## Style

- Match the surrounding code; no new dependencies without a reason.
- Commit messages: a short imperative summary line, then a body if needed.
- Do not push without being asked.
- Versions are Major.Minor.Bugfix (semver), kept in `frontend/package.json`
  (and the two top `version` fields of `package-lock.json`). New features
  bump Minor, fixes bump Bugfix.

## Pushing and releases

- **"push"** on its own means commit and push to `main`, nothing more: no
  version bump, no tag, no release.
- **"push as X.Y.Z"** (any push that names a version) is a release:
  1. set the version to X.Y.Z;
  2. add a `## X.Y.Z (YYYY-MM-DD)` section at the top of `CHANGELOG.md`
     explaining the changes since the last release, in plain words for the
     user, under `### Added` / `### Changed` / `### Fixed`. When the
     schema changed, start it with the `**Upgrade:**` line used in earlier
     entries (stories upgrade on first open, it can't be undone, export
     first);
  3. commit, tag `vX.Y.Z`, push `main` and the tag;
  4. `gh release create vX.Y.Z --title "Polaris X.Y.Z" --notes-file <file>`
     with that same section as the notes (it becomes the latest release).
- If changes were pushed without a release since the last one, the next
  release's notes cover them too.
