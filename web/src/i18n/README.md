# Adding a language

1. Copy `locales/en.json` to `locales/<code>.json` (e.g. `fr.json`, `pt-BR.json`).
2. Translate the values only. Keep keys, `{placeholders}` and `{'@'}` exactly as in English.
3. Run `npm test`. It fails on unknown keys or changed placeholders.
4. Reload. The language picker appears automatically.

Missing keys fall back to English. Do not translate keys that are not in `en.json`.
