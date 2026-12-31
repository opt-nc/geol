# Reference responses

Trimmed from real responses captured on 2026-12-31. The command tests serve these files
instead of the network; any URL without a file is an error.

| File | Source URL |
|------|------------|
| `products.json` | https://endoflife.date/api/v1/products |
| `products/<name>.json` | https://endoflife.date/api/v1/products/&lt;name&gt; |
| `categories.json` | https://endoflife.date/api/v1/categories |
| `categories/framework.json` | https://endoflife.date/api/v1/categories/framework |
| `tags.json` | https://endoflife.date/api/v1/tags |
| `tags/javascript-runtime.json` | https://endoflife.date/api/v1/tags/javascript-runtime |
| `github-latest.json` | https://api.github.com/repos/opt-nc/geol/releases/latest |
| `markdown/<name>.md` | https://raw.githubusercontent.com/endoflife-date/endoflife.date/refs/heads/master/products/&lt;name&gt;.md |

`products/<name>/releases/<version>` has no file: the answer is the matching release of
`products/<name>.json`, or 404. A Markdown page without a file is also 404.

## Edited values

- `nodejs`: release list reduced and dates rounded to give past, near and future end of life.
- `centos`: releases `99` (ends in 2999) and `rolling` (no end of life date) do not exist.
- `claude`: the Markdown page is only available under the alias `anthropic-claude`.

`centos` only has dates long past, in 2999 or absent: use it where a command compares dates
with today.
