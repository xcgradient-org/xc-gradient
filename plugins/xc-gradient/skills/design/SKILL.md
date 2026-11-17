---
name: design
description: How an XC Gradient tool screen is built - only the kit's parts, with the props the kit lists. Use whenever you edit a tool's screen code under source/frontend/.
---

# Design a tool screen with the kit

A tool screen is drawn only from the kit's parts, so every screen looks like the rest of the platform.

- **The parts and their props** are in the installed kit's `src/kit.json`, in the folder the change-tool skill's setup step printed
  (`kit: <folder>`): for each part its `name`, its `job`, its `props` (name, type, whether required, what it
  does) and one `example`. Read it before you write a part; use only a part and a prop it lists. `KIT.md`
  in the same folder explains them.
- **Import** a part the way the screen's own files already do, from `@screen/kit` (the kit's folder in a
  tool build): `import { Chart } from "@screen/kit";`. Add a name to the existing import line.
- **A chart's type is one prop.** `Chart` draws `type="bar"`, `"line"`, `"area"` or `"pie"` from the same
  `data` and `series`: to turn bars into lines, change `type="bar"` to `type="line"` and keep the rest.
  Remove a prop only when `kit.json` says the new type does not take it.
- **Never** draw a control or a chart by hand (`<button>`, `<input>`, `<select>`, `<table>`, `<svg>`), add a
  colour, or restyle a part with classes beyond layout (gaps, widths, grids). When no part does the job,
  tell the person instead of drawing one.
- Keep the screen's words in the person's language, as the screen already has them.
