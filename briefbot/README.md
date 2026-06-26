# BriefBot — Web Version

A web front-end for your BriefBot CLI agent, deployable on Vercel.

## ⚠️ Before anything else: rotate your credentials

Your original CLI code had a real Groq API key and Gmail app password
hardcoded in `main.go`. Treat both as compromised:

1. Go to https://console.groq.com and **revoke/regenerate** that API key.
2. Go to your Google Account → Security → App Passwords and **revoke**
   `auktgxorzfxzgsit`, then generate a new one if you still want email
   sending.
3. Never paste the new values into any file you `git add`. They go into
   environment variables only (see below).

## What changed from your CLI version

- The 7 tools are the same logic, moved into `internal/briefbot/core.go`
  so both API endpoints can share them.
- No more global `deadlineTracker` slice — Vercel runs each request in an
  isolated, possibly-different instance, so in-memory state doesn't
  persist reliably between requests. The deadline is now returned in the
  JSON response for that single letter instead. (If you want deadlines to
  persist across visits, that needs a real database — happy to add one,
  but it's out of scope for "get the demo working.")
- `fmt.Printf` terminal logs are gone (there's no terminal in a web
  request) — status/progress now lives in the JSON response and the
  frontend's status line.
- PDF uploads are written to Vercel's writable `/tmp` directory, read
  with your existing `pdf` library, then deleted.

## Project structure

```
briefbot/
├── api/
│   ├── analyze.go       → POST /api/analyze   (main agent pipeline)
│   └── send-email.go    → POST /api/send-email
├── internal/briefbot/
│   └── core.go           → shared logic (Groq, PDF, search, email, etc.)
├── public/
│   └── index.html        → the form + results UI
├── go.mod
├── vercel.json
└── .env.example
```

## 1. Test locally first

You'll need:
- Go installed (1.22+)
- Node.js installed (for the Vercel CLI)

```bash
npm i -g vercel
cd briefbot
cp .env.example .env.local
# edit .env.local and paste in your NEW (rotated) Groq key
vercel dev
```

This starts a local server (usually `http://localhost:3000`) that mimics
Vercel's production environment, including env vars and routing — test
the full flow here before deploying.

Try:
- Pasting a sample German letter and clicking "Analyze letter"
- Uploading a small PDF
- If you set Gmail env vars, test "Send by email" with your own address
  first

## 2. Deploy to Vercel

**Option A — via GitHub (recommended for hackathons, gives you CI on push):**

1. Push this folder to a new GitHub repo (the `.gitignore` already keeps
   `.env.local` and `.vercel` out of it — double check `git status` before
   your first commit shows no secrets).
2. Go to https://vercel.com/new, import the repo.
3. Before the first deploy, add Environment Variables in the project
   settings:
   - `GROQ_API_KEY` (required)
   - `GMAIL_FROM_EMAIL` (optional, only for email sending)
   - `GMAIL_APP_PASSWORD` (optional, only for email sending)
4. Deploy. You'll get a URL like `briefbot.vercel.app`.

**Option B — via CLI (fastest for a quick demo link):**

```bash
cd briefbot
vercel
# follow prompts to link/create a project
vercel env add GROQ_API_KEY
# (paste your rotated key when prompted, choose Production + Preview)
vercel --prod
```

This prints your live URL directly in the terminal.

## 3. Things worth knowing before judging

- **Cold starts**: the first request after idle time can take a few extra
  seconds while Vercel spins up the function. Don't panic if the first
  test of the day is slower — demo it once before judges see it so it's
  "warm."
- **Groq rate limits**: if you hit Groq's free-tier rate limit during
  back-to-back demo testing, `callGroq` will return an error that surfaces
  in the UI status line rather than crashing.
- **PDF size**: capped at 10MB in `analyze.go` — fine for letters, just
  know it's there if someone tries a huge scanned file.
- **No persistent deadline tracker across users/sessions** — by design,
  for the reasons above. If a judge asks "where do deadlines get stored
  long-term," the honest answer is "that's the next milestone, needs a
  database," which is a fine thing to say in a hackathon pitch.

## Adding monetization later (not needed for the demo)

When you're ready, the cleanest next steps would be:
- A simple request counter tied to a cookie/IP or login, capped at N free
  analyses, stored in a small DB (e.g. Vercel Postgres or Supabase) — not
  in-memory, for the same reason the deadline tracker had to move.
- Stripe Checkout for upgrading, gating the `/api/analyze` route on
  subscription status.

Don't build this before judging unless a judge specifically asks for a
live payment flow — it adds real failure surface for no demo value.
