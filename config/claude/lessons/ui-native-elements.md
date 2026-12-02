---
triggers:
  - "**/*.{tsx,jsx,vue,svelte,html}"
---
Never use native interactive elements: no native date picker, raw `<select>`,
`<datalist>`, browser `<dialog>`, `confirm()` or `alert()`. Use shadcn/ui + Radix
(`components/ui/**` is exempt). Text, email, password, number, search inputs and
`<textarea>` stay native. Before finishing, `rg` the touched files for
`<select`, `<datalist`, `<dialog`, `confirm(` and `alert(`; none may remain.
