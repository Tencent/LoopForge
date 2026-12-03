# Source localization audit

This optional, read-only tool inventories candidate UI strings in the checked-in
platform JavaScript, JSX and HTML. It produces JSON with source locations,
target locale, translation status and numbered interpolation markers. It does
not call a model, translate user data, modify catalogs or change runtime behavior.

Install the existing locked chatbot development dependencies (Node 22+):

```sh
npm --prefix chatbot ci --include=dev
node scripts/audit-localization.mjs --english-runtime --residual-pattern '\p{Script=Han}'
node --test scripts/audit-localization.test.mjs
```

For another language, provide a plain JSON mapping of source strings to target
strings. For example, `{"开始":"Starten","任务 __LF0__":"Aufgabe __LF0__"}`:

```sh
node scripts/audit-localization.mjs --target-locale de --catalog de.json --output .local/i18n-de.json
node scripts/audit-localization.mjs --source-locale ru --source-pattern '\p{Script=Cyrillic}' --target-locale fr --catalog fr.json
```

The default source selector is Han script. For languages sharing a script,
choose a suitable pattern or inventory all nonempty literals with
`--source-pattern .`. The source and target locale labels are BCP 47 tags,
not automatic language detection. Use `--residual-pattern` only when it is
appropriate for the target language (for instance, not Han for Japanese).

## Agent-assisted review

Read `candidates` in the report. Resolve missing entries against their file and
line, preserving numbered placeholders and technical identifiers. Review
permission, deletion, approval and security copy manually. Do not treat
internal protocol values or prompt fragments as UI labels. A candidate marked
`candidate-translated` is not proof of correct translation or actual rendering.
The inventory includes some non-UI literals and does not cover Go errors,
CSS-generated content, runtime data, or every composed string. The existing
English runtime is supported explicitly; other locales use exact JSON lookup
and require a separate runtime integration.

Use `--fail-on-missing` for curated inputs where all candidates are expected
to have translations. Parse failures always produce a nonzero exit status.
Reports default to the ignored `.local/` directory and need not be committed.
No external translation model or service is required.

## Go backend and model-facing instructions

The standard-library Go scanner complements the frontend inventory. It records
decoded string literals, physical source locations, AST scope and context,
original UTF-8 byte offsets, and source-file SHA-256. It includes errors,
tool descriptions and embedded schemas, prompt fragments, protocol values and
other string literals; inclusion is not a recommendation to translate a value.
Comments, tests, symlink files and generated/vendor directories are excluded.
Source roots are internal, cmd, deploy, web and docs/api.

```sh
python3 scripts/audit-backend-localization.py --output .local/backend-zh-en.json
python3 scripts/audit-backend-localization.py --source-locale ru --source-pattern '\p{Cyrillic}' --target-locale fr --output .local/backend-ru-fr.json
go test ./scripts/i18n-backend-audit
```

Use Go regular-expression syntax for the backend selector (for example
`\p{Han}`). Locale labels describe the intended translation, not automatic
language detection. Parse errors stop the inventory with a nonzero exit code.
Use the report for agent-assisted review, preserving protocol identifiers,
format directives, schema structure, security constraints and prompt behavior.
The scanner makes no runtime changes and neither reads database records nor
sends text to a translation service.
