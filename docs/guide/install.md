---
title: Install
nav_order: 1
---

# Install

This sets up Shigoto on one Linux server with Docker Compose, using the
published images. You need about 15 minutes.

<div class="callout-warn" markdown="1">
**Early-stage software, not a full accounting package or tax/legal advice.**
No payroll, live bank feeds or ATO lodgement. Read the
[known limitations](https://github.com/Connor-Ryan-1998/shigoto/blob/main/docs/development.md#pre-deployment-risks)
and set up [backups](backups-upgrades.md) before you enter real data.
</div>

Just want a look first? The [quickstart in the README](https://github.com/Connor-Ryan-1998/shigoto#quickstart)
runs a throwaway local copy with a test mail catcher.

## What you need

- A Linux server (amd64 or arm64) with Docker and Docker Compose 2.24.4 or newer.
- A domain or subdomain pointing at the server, for example `shigoto.example.com`.
- A reverse proxy that handles HTTPS. The examples below use
  [Caddy](https://caddyserver.com/); any proxy works.
- Optional: an SMTP account for sending invites and sign-in links. See
  [Integrations](integrations.md#email-smtp).

## 1. Download the compose file

```bash
mkdir -p ~/shigoto && cd ~/shigoto
curl -fsSL -o compose.selfhost.yml \
  https://raw.githubusercontent.com/Connor-Ryan-1998/shigoto/main/deploy/compose.selfhost.yml
curl -fsSL -o .env \
  https://raw.githubusercontent.com/Connor-Ryan-1998/shigoto/main/deploy/selfhost.env.example
chmod 600 .env
```

The compose file runs two containers:

- `db`: PostgreSQL with pgvector. It isn't reachable from outside Docker.
- `app`: Shigoto, listening on `127.0.0.1:8080` only.

Both are pinned to the same release tag. Uploaded files and the database
live in the Docker volumes `shigoto-selfhost_files` and
`shigoto-selfhost_pgdata`. The fixed project name `shigoto-selfhost` keeps
them separate from a development checkout's stack.

## 2. Configure

Edit `.env`:

1. Set `POSTGRES_PASSWORD` to a long random value. `openssl rand -hex 24`
   gives one without characters that need escaping.
2. Set `SHIGOTO_BASE_URL` to the public address, exactly as people type it,
   for example `https://shigoto.example.com`. Shigoto uses it in emailed links
   and webhooks, and it rejects browser requests from any other origin, so
   a mismatch shows up as failed sign-ins.
3. Optionally, fill in the SMTP settings.

Every other setting is optional. They're all listed on the
[Configuration](configuration.md) page.

## 3. Start

```bash
docker compose -f compose.selfhost.yml up -d --wait db
docker compose -f compose.selfhost.yml up -d app
curl -fsS --retry 10 --retry-connrefused --retry-delay 2 http://127.0.0.1:8080/healthz
```

The last command prints `ok` once database migrations have run. The app
container has no built-in healthcheck because the image contains only the Shigoto
binary. Use `/healthz` in your proxy or monitoring instead.

## 4. Create the first owner

This creates your organisation and its owner account. Run it once. The
password is read from standard input so it doesn't end up in your shell history.

```bash
read -rs -p "Owner password: " OWNER_PASSWORD; printf '\n'
printf '%s\n' "$OWNER_PASSWORD" | docker compose -f compose.selfhost.yml exec -T app \
  /shigoto admin create-owner --org-slug me --org-name "My business" --email you@example.com
unset OWNER_PASSWORD
```

Pick your own `--org-slug`: a short lowercase name, used in URLs and Stripe
settings. Invite everyone else (staff, bookkeepers, tenants, clients) from
**Members** once you're signed in.

## 5. Put HTTPS in front

Point your reverse proxy at `127.0.0.1:8080`. With Caddy installed on the
same server, this is the whole `Caddyfile`:

```caddyfile
shigoto.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

With nginx or Traefik, proxy all paths to `http://127.0.0.1:8080` and pass
`X-Forwarded-For`. Don't put an extra login (forward auth, basic auth) in
front of `/webhooks/` or the tenant and client portals: Stripe and your
customers need to reach them directly.

The example `.env` already trusts the proxy:
`SHIGOTO_TRUSTED_PROXY=172.30.250.1/32`. That lets login rate limiting and
signing records see real visitor IPs. Traffic sent to `127.0.0.1:8080` reaches
the container from the compose network's gateway, which the compose file fixes
at `172.30.250.1`. If that range clashes with another network on your server,
change the subnet in `compose.selfhost.yml` and this value together. If your
proxy runs on another machine, set it to that machine's address instead.

Open your `SHIGOTO_BASE_URL` and sign in.

## Next steps

- [Back up](backups-upgrades.md) the database and the uploaded files.
- Set up [email, SSO, Stripe or the AI assistant](integrations.md).
- Watch [releases](https://github.com/Connor-Ryan-1998/shigoto/releases) for
  upgrades.
