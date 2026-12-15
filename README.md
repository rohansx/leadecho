<div align="center">

# LeadEcho

**Find the people already asking for what you sell.**

LeadEcho reads Reddit, Hacker News, X, LinkedIn and developer communities on a schedule,<br>
keeps the posts that look like someone who could buy, explains why, and drafts a reply you approve.

[Hosted version](https://leadecho.app) · [Self-host](#self-hosting) · [Docs](./docs) · [Agent skills](./docs/skills)

[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue.svg)](./LICENSE)
![Go](https://img.shields.io/badge/Go-1.25-00ADD8?logo=go&logoColor=white)
![React](https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=black)
![Postgres](https://img.shields.io/badge/Postgres-16%20%2B%20pgvector-4169E1?logo=postgresql&logoColor=white)

<img src="./docs/images/homepage.jpg" alt="LeadEcho homepage" width="100%">

</div>

## Why

Keyword alerts tell you a word was mentioned. They don't tell you that someone in r/SaaS
has a budget, a deadline and the exact problem you solve, buried 40 comments into a thread.

LeadEcho reads the whole thread, scores every post for buying intent, and shows you the
handful worth answering each day, with the reason it picked them and a first draft that
answers the question before it mentions your product. You edit it and post it yourself.

<img src="./docs/images/inbox.jpg" alt="The LeadEcho inbox reading a Reddit thread and scoring a buyer at 9.2" width="100%">

## Features

**Finding**
- **10 sources:** Reddit (posts and comments), Hacker News, X, LinkedIn, Bluesky, Dev.to, Lobsters, Indie Hackers, Google News and web-wide search through Exa.
- **Meaning, not keywords:** posts are matched against the pain points you describe using embeddings, then classified by an LLM (`buy_signal`, `recommendation_ask`, `comparison`, `complaint`).
- **Zero-config onboarding:** paste your URL; LeadEcho reads your site and writes your profile, pain points and starting keywords.
- **Hiring and company signals:** companies hiring for the role your product replaces, with the people to contact.
- **Competitor watch:** people complaining about, or comparing, the tools you replace.

**Replying**
- **Drafts grounded in your docs:** replies draw on a knowledge base built from your site, so they answer with facts instead of filler.
- **Community-aware:** subreddit rules are checked before you post, and Hacker News drafts are never written automatically.
- **Chrome extension:** a side panel with your reply queue on Reddit, X, LinkedIn and HN.

**Closing the loop**
- **Attribution:** each reply gets a tracked link, so you can see clicks, signups and revenue per thread.
- **CRM sync:** leads, stage changes and conversions go to HubSpot, Attio or a signed webhook.
- **MCP server and REST API:** work your inbox from Claude, ChatGPT or your own scripts ([agent skills](./docs/skills)).
- **Bring your own model:** Anthropic, OpenAI, DeepSeek, GLM, NVIDIA, OpenRouter or Ollama.

## Self-hosting

You need Docker with Compose and an API key for one LLM provider.

```bash
git clone https://github.com/rohansx/leadecho.git
cd leadecho
cp .env.example .env
```

Edit `.env`. These are the lines the bundled stack needs:

```env
POSTGRES_PASSWORD=<a strong password>
DATABASE_URL=postgres://leadecho:<same password>@postgres:5432/leadecho_dev?sslmode=disable
REDIS_URL=redis://redis:6379/0
FRONTEND_URL=http://localhost:3100
ANTHROPIC_API_KEY=sk-ant-...      # or OPENAI_API_KEY, DEEPSEEK_API_KEY, OPENROUTER_API_KEY, ...
VOYAGE_API_KEY=                   # optional: embeddings for meaning-based matching
```

Start it:

```bash
docker compose -f docker-compose.dokploy.yml up -d --build
```

Open http://localhost:3100, create an account and paste your product's URL. Migrations run
automatically before the API starts. This is the same compose file that runs leadecho.app.

### Before you expose it

1. Put it behind HTTPS (Caddy, Traefik, nginx) and set `FRONTEND_URL` to the public URL.
2. Set `ENVIRONMENT=production`. The API then refuses to start without a strong `JWT_SECRET`
   and a different `ENCRYPTION_KEY` (`openssl rand -hex 32` for each). Don't change
   `ENCRYPTION_KEY` later: stored provider keys and CRM tokens would become unreadable.
3. Set `TRUSTED_PROXY_HOPS` to the number of proxies in front of the API, so rate limits see real client IPs.
4. Optional: `RESEND_API_KEY` for email verification and password reset, and Google or GitHub
   OAuth apps with the callback `<FRONTEND_URL>/api/v1/auth/<provider>/callback`.

### Sources and their keys

| Source | Needs |
|---|---|
| Reddit, Hacker News, Dev.to, Lobsters, Indie Hackers | Nothing (public APIs). Reddit OAuth (`REDDIT_CLIENT_ID`) raises rate limits. |
| Google News | `GOOGLE_NEWS_ENABLED=true` |
| Bluesky | `BLUESKY_HANDLE` and `BLUESKY_APP_PASSWORD` |
| X and LinkedIn | `TREG_TOKEN` ([treg](./docs/treg-integration.md), a hosted search API; no cookies or logged-in sessions) |
| Web-wide search | `EXA_API_KEY` |

Every variable is documented in [`.env.example`](./.env.example).

## Development

Requirements: Go 1.25, Node 22 with pnpm, Docker.

```bash
make install   # Go tools, dashboard dependencies
make up        # Postgres + Redis in Docker, API on :8090, dashboard on :3100
make logs      # tail both
make down      # stop everything
```

| Command | What it does |
|---|---|
| `make api-test` | Go tests (database tests run when Postgres is up) |
| `make web-check` | TypeScript check for the dashboard |
| `cd .e2e && npx playwright test` | Playwright end-to-end tests (see [`.e2e/E2E-NOTES.md`](./.e2e/E2E-NOTES.md)) |
| `make migrate-new name=...` | New Goose migration in `backend/migrations` |
| `make sqlc` | Regenerate Go code after changing SQL in `backend/internal/database/queries` |
| `make extension` | Build and zip the Chrome extension (downloadable from Settings) |

## How it works

```
             ┌──────────────── every few minutes ────────────────┐
             ▼                                                   │
   Reddit · HN · X · LinkedIn · Bluesky · Dev.to · ...           │
             │                                                   │
             ▼                                                   │
   rules filter ─▶ embedding match ─▶ LLM intent + lead score    │
   (spam, length)  (your pain points)  (why it's a lead)         │
             │                                                   │
             ▼                                                   │
   inbox ─▶ draft reply (knowledge base) ─▶ you post ─▶ tracked link ─▶ CRM
```

| Path | What lives there |
|---|---|
| `backend/` | Go API and worker: chi, pgx, sqlc, Goose migrations |
| `backend/internal/monitor` | Source crawlers, scoring pipeline, hiring and competitor signals |
| `backend/internal/llm` | Provider router (BYOK), prompts, cost tracking |
| `backend/internal/mcp` | MCP server for agents |
| `dashboard/` | React 19, Vite, TanStack Router, Tailwind 4: the landing page and the app |
| `extension/` | Chrome extension (WXT, Manifest V3) |
| `identity-engine/` | Python sandbox that links a post's author to a real person and company |
| `docs/` | Architecture notes and [agent skills](./docs/skills) |

## Contributing

Issues and pull requests are welcome. For anything larger than a bug fix, please open an
issue first so we can agree on the approach. Run `make api-test` and `make web-check` before
sending a PR.

## License

[AGPL-3.0](./LICENSE). You can use, modify and self-host LeadEcho freely. If you run a
modified version as a service for others, you must publish your changes under the same license.
