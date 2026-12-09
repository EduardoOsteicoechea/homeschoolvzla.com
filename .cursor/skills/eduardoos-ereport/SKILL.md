---
name: eduardoos-ereport
description: >-
  Sync Eduardo OS eReport org reports via the public rate-limited API: open or
  edit issues on the website, get/post payloads with an API key (append or
  replace). Website-registration binding for the site Connector / quick modal.
  Optional local execution ledger under .ereport/execution/ requires explicit
  user ACCEPT before enable. Use when the user mentions eReport, Issue Tracker,
  .ereport connector, eos_live_ keys, website registration, org reports,
  execution log, or mapping QA/quejas into a remote report.
disable-model-invocation: true
---

# Eduardo OS eReport API skill

**Install location:** project sidecar **`.ereport/`** (this connector repo).  
**Before first run:** read [CAVEATS.md](CAVEATS.md).  
**Live API contract:** always `GET /api/v1/docs` first (see [reference.md](reference.md)).  
**CLI:** `.ereport/ereport_client.py` · **Local log:** `.ereport/execution_log.py`  
**Spec:** `.ereport/EXECUTION_LOG.md`

Repo: https://github.com/EduardoOsteicoechea/eduardoos-ereport-connector  
Docs: https://eduardoos.com/api-docs

## Website registration binding (site Connector)

Documented in live `GET /api/v1/docs` → `payloadSchema.ereport.websiteRegistration` and `webConnector.features`.

1. Hub: create report with purpose **Website registration** (one per owner; default **Other**).
2. Cookie `GET /api/ereport/access` → `websiteRegistration: { orgId, reportId, tema } | null`.
3. eduardoos.com chrome: header **bug_report** (left of the menu opener) only with entitlement + binding → choice **Details** (quick issue modal) or **Screenshot** (viewport capture, fullscreen crop/draw, then title, then optional description; image on `imagesIncidencia`).
4. Android: hub purpose `android_registration` + `androidPackage`. `GET /api/ereport/access` → `androidRegistrations`. Quick issue sends `androidPackage` instead of `hostOrigin`.
5. Quick modal **settings** (gear) opens a settings dialog: default section + subsection in `localStorage` (`ereport.connector.defaults`); **Advanced** → `/ereport/web-connector` (save alerts).
6. `.ereport/.env`: `EDUARDOOS_ORG_ID` / `EDUARDOOS_REPORT_ID` = that report. API still allows all owned reports; UI locks to the binding.
7. Without binding: Connector / bug button hidden; use hub + local `.ereport` file (dev reporting).

## Mandatory: execution-logging consent (before Mode D)

When implementing or wiring eReport in a host repo, the agent **must notify the user** that an optional **execution logging extension** exists, and **must wait for an explicit choice** before enabling it.

1. Show the prompt (or run `python .ereport/execution_log.py prompt`).
2. Ask the user to **ACCEPT** or **REJECT** logging.
3. Record the choice:

```bash
python .ereport/execution_log.py accept   # user accepted
# or
python .ereport/execution_log.py reject   # user rejected
```

| User choice | Agent behavior |
|-------------|----------------|
| **ACCEPT** | Run `enable`, then treat detailed ledger logging as a **standing rule**: identity → ingest after work units → digest before closeouts; map `fail\|review` via `to-ereport` + API `append` when syncing opens. Fail-soft (log IO never aborts host work). |
| **REJECT** | Do **not** call `enable` / `ingest`. Still may sync the Issue Tracker via API (`append` / `replace`) using the agent’s own report workflow — no `.ereport/execution/` ledger. |
| **Unset** | Do not enable logging. Ask again if the task needs evidence tracking. |

Never enable logging silently. Never imply REJECT blocks eReport API sync.

## When to use

- Add **new open issues** (`append`) or bootstrap a full seed (`replace`)
- After **ACCEPT**: keep agent/CI evidence in **`.ereport/execution/`** (consumer project)
- Map `fail|review` steps → append POST body (`to-ereport`) then remote POST

## Modes (pick one)

| Mode | Use when |
|------|----------|
| **A** | Report not open yet — guide human on the website |
| **B** | Sync via API key (docs → get → append or replace → post) |
| **C** | Parse complaints → append open issues → post |
| **D** | Local execution log — **only after user ACCEPT** |
| **W** | Web project — mount `https://eduardoos.com/ereport/embed.js` with website-registration org/report |
| **S** | Site shell on eduardoos.com — bug_report → Details or Screenshot (see Website registration) |

### Mode W (web embed)

```html
<link rel="stylesheet" href="https://eduardoos.com/ereport/embed-theme.css" />
<script src="https://eduardoos.com/ereport/embed.js"></script>
<script>
  EduardoOSEreport.mount({
    orgId: "WEBSITE_REGISTRATION_ORG_ID",
    reportId: "WEBSITE_REGISTRATION_REPORT_ID",
    menuSelector: "#main-menu nav",
    label: "eReport",
    baseUrl: "https://eduardoos.com"
  });
</script>
```

Opens `/ereport/web-connector` in an iframe (session + subscription; no API key). Prefer the website_registration ids. Granular `POST`/`PATCH` section/group/item routes (see live docs).

**Theme:** override `--eos-ereport-*` from `embed-theme.css` and style `.eos-ereport-embed-menu-btn` like the host nav. Default chrome is intentional fallback only — each site should make it look native.

### Mode B (API — docs first)

```bash
python .ereport/ereport_client.py docs
python .ereport/ereport_client.py request GET /api/v1/ereport/access
python .ereport/ereport_client.py request GET /api/v1/ereport/orgs/$ORG/reports/$REPORT
python .ereport/ereport_client.py request POST /api/v1/ereport/orgs/$ORG/reports/$REPORT --file .ereport/body.json
```

### Branch snapshot

A branch is a frozen copy of the main report. Later edits on main do not enter it. This is not version control: the connector does not merge, refresh, or write the snapshot.

```bash
python .ereport/ereport_client.py branches
python .ereport/ereport_client.py branch snapshot
python .ereport/ereport_client.py branch use USER_ID
python .ereport/ereport_client.py get
python .ereport/ereport_client.py branch clear
python .ereport/ereport_client.py branch compare LEFT RIGHT
```

`LEFT` and `RIGHT` are `main` or a `creatorUserId`. Compare lists issues that exist on only one side and issues whose text or status differ. It does not merge and it does not write either side.

`branch use` writes `EDUARDOOS_BRANCH_ID`. Paste the same Branch ID from the eReport IDs dialog (Copiar branch, or Copiar todos). While it is set, `get` and a GET of the connected report path download that snapshot. `put` still writes the main report and leaves the snapshot unchanged. Only the branch creator can edit that snapshot, from the signed-in editor.

### Mode I (issue images — website screenshots / attach)

Agents use **v1 API-key** image routes only (cookie `/api/ereport/…/images` returns 401 without a browser session).

```bash
python .ereport/ereport_client.py docs   # must list POST+GET …/images
# Download incidencia screenshot before coding:
python .ereport/ereport_client.py request GET \
  /api/v1/ereport/orgs/$ORG/reports/$REPORT/images/$IMAGE_ID \
  --out .ereport/tmp/$IMAGE_ID.jpg
# Upload then attach on item:
python .ereport/ereport_client.py upload-image --file ./shot.png
# → put {id,url,mime} into imagesIncidencia | imagesSolucion | images, then PATCH item
```

Never use cookie image URLs without a session. Do not commit `.ereport/tmp/` binaries or `.env`.

### Mode D (local execution log — consent first)

```bash
python .ereport/execution_log.py prompt          # show user; wait for answer
python .ereport/execution_log.py accept          # only if user accepts
python .ereport/execution_log.py enable
python .ereport/execution_log.py identity --file identity.json
python .ereport/execution_log.py ingest --file run.json
python .ereport/execution_log.py digest --stream … --step-id …
python .ereport/execution_log.py to-ereport
```

**If logging was ACCEPTED**, agents must incorporate these standing rules:

1. Publish/refresh **identity** (last-executed wins) when a process starts.
2. **Ingest** a portable run (or step batch) after meaningful work units.
3. Before coding closeouts / claiming fixes: emit a **digest** (index-first; never dump full DB into chat).
4. Prefer **append** of new `reprobado` items from `fail|review|error`; never auto-close via append.
5. Fail-soft: ledger IO errors → status line, continue host work.
6. Never print API keys; never push `.ereport/execution/` runtime data to the connector upstream remote.

**Read order:** `consent` → `last_status` → `identity` → `executions.index.json` → one run.

## Hard rules

1. Never print the API key.  
2. **The CLI loads live `GET /api/v1/docs` before every command and stops if that call fails.** Do not treat `docs.catalog.json` as the contract. Do not call the API another way until that live catalog has been fetched in the same run.  
3. Default POST **`append`**: cannot modify existing item ids; new items need `incidencia` + `reprobado`.  
4. **`replace`** only for explicit full sync + `confirmOverwrite: true`.  
5. Append **cannot** close issues (`reprobado` → `aprobado`).  
6. Honor **60 req/min/key**.  
7. End API writes with `Ver reporte: <viewUrl>`.  
8. **Never enable execution logging without user ACCEPT.**  
9. If REJECT: sync report without ledger; if ACCEPT: detailed ledger logging is mandatory for that project’s agent workflow.
