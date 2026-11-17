---
name: change-tool
description: Change how one of the person's XC Gradient tools looks (a chart, a table, a label, a colour) and hand them a preview link to the new draft. Use when the person asks to change a tool's screen, for example "en Previsión de demanda, cambia el gráfico de barras a líneas".
---

# Change a tool's screen

The person never types a command: you run every step below, and you speak to them in their language
and in plain words. The XC Gradient connector's tools (the person added the connector in the Claude app and its name is theirs,
so the tool names end in `tool_catalog`, `toolkit`, `tool_source`, `draft_upload`, `preview_link`) talk to the platform.
If they are missing, tell the person to add the connector (Ajustes > Conexiones > Conectar Claude) and install
nothing else. The command `"${CLAUDE_PLUGIN_ROOT}/scripts/xcg"` (call it by that path; it is not on your PATH) does the work on this computer.
An address a tool answers works for 5 minutes and only from the shell: use it at once with `curl`, never
open it in the chat. When one has expired, call the tool again.

Work in the folder `xc-gradient/` under the current folder. Below, `<app>` is the tool's `id`.

1. **Find the tool.** Call `tool_catalog` and pick the tool whose name or title matches the request. When
   two match or none does, ask the person which one, with the titles.
2. **Set up this computer.** Call `toolkit` and write its answer, exactly as it came, to
   `xc-gradient/toolkit.json`. Run `"${CLAUDE_PLUGIN_ROOT}/scripts/xcg" setup xc-gradient/toolkit.json`. The first time it downloads about
   300 MB and takes a few minutes; afterwards it says `already set up` at once. It prints the kit's folder:
   the `design` skill reads it.
3. **Get the tool's code.** Call `tool_source` with `app_id`. Its answer has `version_id` (the live
   version) and `url`. Run `curl -fsSL -o xc-gradient/<app>.download.zip '<url>'`, then
   `rm -rf xc-gradient/<app>` (a folder left from an earlier change would mix its files into this
   draft) and `"${CLAUDE_PLUGIN_ROOT}/scripts/xcg" unpack xc-gradient/<app>.download.zip xc-gradient/<app>`. If
   `xc-gradient/<app>/source/frontend/` does not exist, tell the person "this tool cannot be edited yet"
   and stop.
4. **Change the screen.** Edit only files under `xc-gradient/<app>/source/frontend/` (`src/`, and
   `sample.json` when the screen needs new example data). Follow the `design` skill. Change what the person
   asked and nothing else. Never edit `main.py`, `tool.json`, `nodes/` or `screen/`: its `dev` step rebuilds
   `screen/`.
5. **Check it here.** Run `"${CLAUDE_PLUGIN_ROOT}/scripts/xcg" dev xc-gradient/<app>` in the background. It builds the screen and prints
   `open http://127.0.0.1:<port>/dev.html`, the screen drawn with `sample.json`. A build error is printed
   with its file and line: fix the code and run it again. Stop it once the build passes.
6. **Pack it.** Run `"${CLAUDE_PLUGIN_ROOT}/scripts/xcg" pack xc-gradient/<app>`. It prints the zip it wrote, `xc-gradient/<app>.zip`.
7. **Upload the draft.** Call `draft_upload` with `app_id`, then run
   `curl -sS --fail-with-body -T xc-gradient/<app>.zip -H 'Content-Type: application/zip' '<url>'`.
   The answer is the new draft: its `id` is the new version's ID and `live` is `false`. On 422 read the `code` in the
   answer, fix the folder and pack again; on 429 wait a minute and try once more.
8. **Show the preview.** Call `preview_link` with `app_id` and the new draft's `id` as `version_id`. In a
   client that shows forms, a form asks the person first, «Hacer activa» or «Ahora no», with the preview's
   address in it; the answer's `status` is then `live` (made live) or `draft` (not). Without a `status`, run
   `"${CLAUDE_PLUGIN_ROOT}/scripts/xcg" open '<url>'` with its `url`: it opens the preview (the tool's page in
   the web app, read only; the person must be signed in there) in the person's browser, or prints the
   address when this computer has none: then give the person that address.
9. **Hand it over.** Say whether the version is live. A draft is not: the company keeps using the live
   version until the person makes this one live on the card in this chat («Hacer activa esta versión»).
   When the answer's `message` says an operator must review the version first, tell the person. With no
   card and no form, give them the `make_live_at` page, where they press «Hacer activa esta versión» (an
   Undo button follows).

## When something is refused

- A tool answers `insufficient_scope`, or an address answers 401 or 403 after you asked for a new one: the
  connection lacks a permission. Tell the person to disconnect XC Gradient in Claude, connect it again and
  approve the permission, then try again.
- Its `setup` says it could not download from an address: name that address to the person; their network
  (a proxy or firewall) blocks it, and their IT team can allow it. Do not try another source.
- Its `setup` says a download was not the expected file: stop and tell the person. Never install a file
  by another way.
- Its `setup` says Windows comes later: tell the person this works on macOS and Linux for now.
- Its `dev` names a missing file: the tool's code lacks it; tell the person this tool cannot be edited yet.
- Its `pack` refuses a link or a special file: replace it with the file itself, or remove it, and pack again.

Never make a version live yourself, never say a draft is live before the answer says so, and never
change another tool than the one asked.
