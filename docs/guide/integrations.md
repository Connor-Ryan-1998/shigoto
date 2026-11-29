---
title: Integrations
nav_order: 3
---

# Integrations

Everything here is optional. Add the settings to `.env`, then apply them with
`docker compose -f compose.selfhost.yml up -d app`. If a setting is wrong, the
app refuses to start and `docker compose -f compose.selfhost.yml logs app`
tells you which one.

## Email (SMTP) {#email-smtp}

Shigoto sends staff invites, sign-in links for tenants and clients, and
document signing notices. Without email you can still copy invite links and
send them yourself, but tenants and clients can't sign in by emailed link.

Use any SMTP provider (your mail host, Amazon SES, Postmark, Brevo, and so on):

```bash
SHIGOTO_SMTP_HOST=smtp.example.com
SHIGOTO_SMTP_PORT=587
SHIGOTO_SMTP_TLS=starttls
SHIGOTO_SMTP_USERNAME=shigoto@example.com
SHIGOTO_SMTP_PASSWORD=change-me
SHIGOTO_SMTP_FROM=shigoto@example.com
```

For port 465, use `SHIGOTO_SMTP_TLS=tls`. `SHIGOTO_SMTP_FROM` must be a plain
address that your provider lets you send from. Set up SPF and DKIM for that
domain so the emails don't go to spam.

**Check it:** invite yourself at a second address from **Members** and
confirm the email arrives. All settings: [Configuration](configuration.md#email).

## Single sign-on (OIDC) {#single-sign-on-oidc}

Staff (owners, staff and bookkeepers) can sign in through your identity
provider, such as Authentik, Keycloak, Pocket ID, Google or Microsoft Entra.
Tenants and clients always use emailed links, never SSO.

1. In your identity provider, create a confidential OAuth2/OpenID Connect
   client with this redirect URI:

   ```text
   https://shigoto.example.com/api/v1/auth/oidc/callback
   ```

   That's your `SHIGOTO_BASE_URL` followed by `/api/v1/auth/oidc/callback`.
2. Set all three of:

   ```bash
   SHIGOTO_OIDC_ISSUER=https://auth.example.com/application/o/shigoto/
   SHIGOTO_OIDC_CLIENT_ID=...
   SHIGOTO_OIDC_CLIENT_SECRET=...
   ```

How sign-in works:

- **Accounts aren't created automatically.** A staff member must already
  have an account, from accepting an invite, with the same email as in the
  identity provider. An unknown email is turned away.
- **The provider must mark the email as verified** (`email_verified: true`).
- **SSO replaces the password.** The first SSO sign-in removes that
  account's Shigoto password, so from then on it can only sign in through SSO.

**Check it:** the sign-in page shows **Sign in with SSO**. Invite a staff
member, have them accept, then sign in with SSO. All settings:
[Configuration](configuration.md#sso).

## Stripe {#stripe}

Stripe lets customers pay invoices online by card or BECS direct debit. Each
organisation uses its own Stripe account.

1. Find your org slug: it's the `--org-slug` you gave when creating the
   owner.
2. In the Stripe dashboard, add a webhook endpoint for the `invoice.paid`
   event at:

   ```text
   https://shigoto.example.com/webhooks/stripe/<org-slug>
   ```

   Use the slug exactly as it is, for example `my-org`.
3. Add the secret key and the endpoint's signing secret. The variable names
   use the slug in upper case with `-` changed to `_`:

   ```bash
   SHIGOTO_STRIPE_MY_ORG_SECRET_KEY=sk_live_...
   SHIGOTO_STRIPE_MY_ORG_WEBHOOK_SECRET=whsec_...
   ```

Your reverse proxy must let Stripe reach `/webhooks/` without any extra
login in front.

**Check it:** use Stripe test keys first, send a test invoice, pay it with a
test card, and confirm the invoice shows as paid. All settings:
[Configuration](configuration.md#stripe).

## AI strata assistant {#ai-strata-assistant}

The assistant reads strata documents you upload and answers questions about
them. It works with any OpenAI-compatible API, such as OpenRouter, OpenAI, or a local server like
Ollama or vLLM.

```bash
SHIGOTO_LLM_BASE_URL=https://openrouter.ai/api/v1
SHIGOTO_LLM_API_KEY=...
SHIGOTO_LLM_MODEL=...
```

The model that reads PDFs (`SHIGOTO_LLM_EXTRACT_MODEL`, which defaults to
`SHIGOTO_LLM_MODEL`) must accept PDF files.

Semantic search is optional. Without it, document search is full-text only.
To turn it on, add an embeddings endpoint that supports the `dimensions`
parameter:

```bash
SHIGOTO_EMBED_BASE_URL=https://openrouter.ai/api/v1
SHIGOTO_EMBED_API_KEY=...
SHIGOTO_EMBED_MODEL=...
```

Uploaded documents are sent to the provider you configure. Choose one whose
data handling you're comfortable with, or run a model yourself. All settings:
[Configuration](configuration.md#assistant).

## S3 storage {#s3-storage}

To keep uploads in an S3-compatible bucket (Cloudflare R2, AWS S3, Backblaze
B2, MinIO, SeaweedFS) instead of the `files` volume:

```bash
SHIGOTO_STORAGE=s3
SHIGOTO_S3_ENDPOINT=https://<account>.r2.cloudflarestorage.com
SHIGOTO_S3_BUCKET=shigoto
SHIGOTO_S3_ACCESS_KEY_ID=...
SHIGOTO_S3_SECRET_ACCESS_KEY=...
```

Set `SHIGOTO_S3_REGION` for AWS, and `SHIGOTO_S3_PATH_STYLE=false` if your
provider only supports virtual-hosted-style URLs. Changing storage doesn't
move existing files, so choose before you upload anything. All settings:
[Configuration](configuration.md#storage).
