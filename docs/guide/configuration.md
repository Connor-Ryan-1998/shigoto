---
title: Configuration
nav_order: 2
---

# Configuration

Shigoto is configured entirely by environment variables starting with `SHIGOTO_`.
With the [self-host compose file](install.md), put them in `.env` and run
`docker compose -f compose.selfhost.yml up -d app` to apply changes.

Settings are checked at startup. A missing required value, an invalid value,
or a group that's only partly filled in stops the app with an error naming
the variable. Check `docker compose -f compose.selfhost.yml logs app` if it
won't start.

## Core {#core}

| Variable | Required | Default | Description |
|---|---|---|---|
| `SHIGOTO_DATABASE_URL` | yes | | PostgreSQL connection URL. The compose file builds it from `POSTGRES_PASSWORD`. |
| `SHIGOTO_BASE_URL` | yes | | Public address, e.g. `https://shigoto.example.com`. Must be an absolute `http://` or `https://` URL. Used for emailed links, webhooks and SSO redirects, and browser requests from any other origin are rejected. |
| `SHIGOTO_LISTEN` | no | `:8080` | Address the server listens on inside the container. |
| `SHIGOTO_MODULES` | no | all: `property,timesheets,reconciliation,quotes` | Comma-separated modules to turn on. `quotes` needs `timesheets`. |
| `SHIGOTO_TIMEZONE` | no | `Australia/Brisbane` | IANA timezone that invoice issue and due dates are calculated in. |
| `SHIGOTO_SCHEDULER` | no | `on` | `on` or `off`. The hourly background job that creates rent invoices and prunes expired sessions. Keep it `on` unless you run more than one app container. |
| `SHIGOTO_TRUSTED_PROXY` | no | | CIDR of your reverse proxy, e.g. `172.30.250.1/32` (the gateway of the self-host compose network). When a request comes from inside it, the client IP is taken from `X-Forwarded-For`. That IP is used for login rate limiting and signing records. See [Install](install.md#5-put-https-in-front). |

## File storage {#storage}

Uploaded files (receipts, repair photos and videos, signed documents) are
stored on local disk by default. You can use an S3-compatible bucket instead.

| Variable | Required | Default | Description |
|---|---|---|---|
| `SHIGOTO_STORAGE` | no | `disk` | `disk` or `s3`. |
| `SHIGOTO_FILES_DIR` | no | `./data/files` | Directory for uploads with `disk` storage. The compose file sets `/data/files`, on the `files` volume. |
| `SHIGOTO_S3_ENDPOINT` | with `s3` | | S3 API URL, e.g. `https://<account>.r2.cloudflarestorage.com`. |
| `SHIGOTO_S3_BUCKET` | with `s3` | | Bucket name. |
| `SHIGOTO_S3_ACCESS_KEY_ID` | with `s3` | | Access key. |
| `SHIGOTO_S3_SECRET_ACCESS_KEY` | with `s3` | | Secret key. |
| `SHIGOTO_S3_REGION` | no | `auto` | Signing region. `auto` suits Cloudflare R2; use your region for AWS. |
| `SHIGOTO_S3_PATH_STYLE` | no | `true` | Path-style bucket addressing. SeaweedFS and MinIO need `true`; set `false` for virtual-hosted-style providers. |
| `SHIGOTO_S3_PREFIX` | no | | Key prefix, so one bucket can be shared with other apps. |

## Upload limits {#limits}

| Variable | Required | Default | Description |
|---|---|---|---|
| `SHIGOTO_UPLOAD_MAX_BYTES` | no | `1073741824` (1 GiB) | Largest single repair photo, video or voice note. `0` means unlimited. Documents are always capped at 10 MiB. |
| `SHIGOTO_UPLOAD_MIN_FREE_BYTES` | no | `5368709120` (5 GiB) | Uploads are refused when the file store has less free space than this. |

Your reverse proxy may have its own request size limit. Raise it if large
videos fail to upload.

## Email {#email}

Without SMTP, Shigoto still works: invite links are shown for you to send
yourself, but emailed sign-in links (used by tenants and clients) are
unavailable. See [Integrations](integrations.md#email-smtp).

| Variable | Required | Default | Description |
|---|---|---|---|
| `SHIGOTO_SMTP_HOST` | no | | SMTP server. Leave unset to turn email off. |
| `SHIGOTO_SMTP_FROM` | with host | | Sender address, a plain address like `shigoto@example.com` (no display name). |
| `SHIGOTO_SMTP_TLS` | no | `starttls` | `starttls`, `tls` (implicit TLS, usually port 465) or `none`. `none` is only allowed for `localhost`, `127.0.0.1`, `::1` or `mailpit`. |
| `SHIGOTO_SMTP_PORT` | no | `587`, or `465` with `tls`, or `1025` with `none` | SMTP port. |
| `SHIGOTO_SMTP_USERNAME` | no | | SMTP username. |
| `SHIGOTO_SMTP_PASSWORD` | no | | SMTP password. |

## Staff single sign-on (OIDC) {#sso}

Set all three of the issuer, client ID and client secret, or none of them.
See [Integrations](integrations.md#single-sign-on-oidc).

| Variable | Required | Default | Description |
|---|---|---|---|
| `SHIGOTO_OIDC_ISSUER` | for SSO | | Issuer URL from your identity provider. |
| `SHIGOTO_OIDC_CLIENT_ID` | for SSO | | Client ID. |
| `SHIGOTO_OIDC_CLIENT_SECRET` | for SSO | | Client secret. |
| `SHIGOTO_OIDC_SCOPES` | no | `openid email profile` | Space-separated scopes to request. |

## Stripe payments {#stripe}

Stripe is set per organisation. `<ORGSLUG>` is the org slug in upper case
with `-` replaced by `_`, so the org `my-org` uses
`SHIGOTO_STRIPE_MY_ORG_SECRET_KEY`. See [Integrations](integrations.md#stripe).

| Variable | Required | Default | Description |
|---|---|---|---|
| `SHIGOTO_STRIPE_<ORGSLUG>_SECRET_KEY` | for Stripe | | Stripe secret key for that org. |
| `SHIGOTO_STRIPE_<ORGSLUG>_WEBHOOK_SECRET` | for Stripe | | Signing secret of that org's webhook endpoint. |

## AI strata assistant {#assistant}

The assistant reads uploaded strata documents and answers questions about
them. It's off unless the three `SHIGOTO_LLM_*` connection settings are set.
Any OpenAI-compatible API works. See [Integrations](integrations.md#ai-strata-assistant).

| Variable | Required | Default | Description |
|---|---|---|---|
| `SHIGOTO_LLM_BASE_URL` | for assistant | | API root, e.g. `https://openrouter.ai/api/v1`. `/chat/completions` is appended. |
| `SHIGOTO_LLM_API_KEY` | for assistant | | API key. |
| `SHIGOTO_LLM_MODEL` | for assistant | | Model that answers questions. |
| `SHIGOTO_LLM_EXTRACT_MODEL` | no | same as `SHIGOTO_LLM_MODEL` | Model that reads uploaded PDFs. It must accept PDF files. |
| `SHIGOTO_LLM_PDF_MODE` | no | `file` | How PDFs are sent. Only `file` is supported. |
| `SHIGOTO_EMBED_BASE_URL` | for semantic search | | Embeddings API root. Optional; without it, document search is full-text only. Needs the `SHIGOTO_LLM_*` settings too. |
| `SHIGOTO_EMBED_API_KEY` | for semantic search | | API key. |
| `SHIGOTO_EMBED_MODEL` | for semantic search | | Embedding model. The endpoint must support the `dimensions` parameter. |
| `SHIGOTO_EMBED_QUERY_PREFIX` | no | | Text added before search queries, for models that expect one. |
| `SHIGOTO_EMBED_DOCUMENT_PREFIX` | no | | Text added before stored passages, for models that expect one. |
