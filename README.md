# Ferret Contrib

First-party modules for [Ferret v2](https://github.com/MontFerret/ferret),
including browser automation, databases, document formats, and AI. Each module
is versioned independently. Browse published versions in the
[Ferret Registry](https://ferretlang.org/registry/).

## Install a module

From the Go project that hosts Ferret, use the
[Ferret v2 CLI](https://github.com/MontFerret/cli/releases) to install a
compatible release. For example:

```sh
ferret mod install montferret/archive
```

For manual registration or module-specific setup, see the module's README or
the [Ferret embedding guide](https://ferretlang.org/docs/embedding/modules/).

## Available modules

| Registry ID | FQL namespace | What it adds |
| --- | --- | --- |
| [`montferret/llm`](modules/ai/llm/README.md) | `AI::LLM` | Generate text, chat, extract structured data, and classify content |
| [`montferret/archive`](modules/archive/README.md) | `ARCHIVE` | Inspect and extract ZIP, TAR, and gzip-compressed TAR archives |
| [`montferret/csv`](modules/csv/README.md) | `CSV` | Read, write, and stream CSV data |
| [`montferret/postgres`](modules/db/postgres/README.md) | `DB::POSTGRES` | Connect to and query PostgreSQL |
| [`montferret/redis`](modules/db/redis/README.md) | `DB::REDIS` | Connect to Redis and run commands |
| [`montferret/sqlite`](modules/db/sqlite/README.md) | `DB::SQLITE` | Open and query SQLite databases |
| [`montferret/pdf`](modules/document/pdf/README.md) | `DOCUMENT::PDF` | Read PDF documents |
| [`montferret/xlsx`](modules/document/xlsx/README.md) | `DOCUMENT::XLSX` | Work with Excel-compatible workbooks |
| [`montferret/jsonl`](modules/jsonl/README.md) | `jsonl` | Decode and encode bounded JSON Lines data |
| [`montferret/rest`](modules/net/rest/README.md) | `NET::REST` | Call REST APIs |
| [`montferret/jwt`](modules/security/jwt/README.md) | `SECURITY::JWT` | Sign, verify, and inspect JSON Web Tokens |
| [`montferret/oauth2`](modules/security/oauth2/README.md) | `SECURITY::OAUTH2` | Use OAuth 2.0 client grants and handle tokens |
| [`montferret/toml`](modules/toml/README.md) | `TOML` | Decode and encode TOML |
| [`montferret/article`](modules/web/article/README.md) | `WEB::ARTICLE` | Extract articles from web pages |
| [`montferret/html`](modules/web/html/README.md) | `WEB::HTML` | Parse and query HTML and automate browser interactions |
| [`montferret/robots`](modules/web/robots/README.md) | `WEB::ROBOTS` | Parse and evaluate robots.txt rules |
| [`montferret/sitemap`](modules/web/sitemap/README.md) | `WEB::SITEMAP` | Discover and parse sitemaps |
| [`montferret/xml`](modules/xml/README.md) | `XML` | Parse, traverse, stream, and encode XML |
| [`montferret/yaml`](modules/yaml/README.md) | `YAML` | Decode and encode YAML |

## Contributing

- [Development, testing, and manifest validation](docs/development.md)
- [Releasing modules and support packages](docs/releases.md)
