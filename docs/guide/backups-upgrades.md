---
title: Backups & upgrades
nav_order: 4
---

# Backups & upgrades

## What to back up

Shigoto keeps data in two places. Back up **both** together; one without the
other won't restore cleanly.

- **The database**: everything except uploaded files. It's in the
  `shigoto-selfhost_pgdata` volume.
- **Uploaded files**: receipts, repair photos and videos, documents and
  signing certificates. They're in the `shigoto-selfhost_files` volume, or in
  your bucket if you use [S3 storage](configuration.md#storage).

The commands below run from the folder holding `compose.selfhost.yml`.

## Back up

```bash
mkdir -p backups
docker compose -f compose.selfhost.yml exec -T db \
  pg_dump -U shigoto -Fc shigoto > "backups/shigoto-$(date +%F).dump"
docker run --rm -v shigoto-selfhost_files:/data:ro -v "$PWD/backups:/backup" \
  alpine:3.22 tar -czf "/backup/files-$(date +%F).tar.gz" -C /data .
```

The app can keep running while you back up. Run this daily, for example from
cron, and copy `backups/` to another machine or to offsite storage. A backup
that only lives on the same disk doesn't protect you from losing that disk.
If you use S3 storage, back up the bucket with your provider's tools instead
of the `tar` step.

## Restore

Stop the app, then recreate the database and the files volume from backups
taken on the same day:

```bash
docker compose -f compose.selfhost.yml stop app
docker compose -f compose.selfhost.yml up -d --wait db
docker compose -f compose.selfhost.yml exec -T db dropdb -U shigoto --force shigoto
docker compose -f compose.selfhost.yml exec -T db createdb -U shigoto shigoto
docker compose -f compose.selfhost.yml exec -T db \
  pg_restore -U shigoto -d shigoto --no-owner < backups/shigoto-2026-11-29.dump
docker run --rm -v shigoto-selfhost_files:/data -v "$PWD/backups:/backup:ro" \
  alpine:3.22 sh -c 'find /data -mindepth 1 -delete && tar -xzf /backup/files-2026-11-29.tar.gz -C /data'
docker compose -f compose.selfhost.yml up -d app
```

Replace the dates with the backup you're restoring. The database is dropped
and recreated rather than overwritten, so nothing added after the backup
survives, such as tables from a newer release. The same goes for files
uploaded after the backup. Practise this once on a spare machine before you
need it.

## Upgrade

Each release is announced on the
[releases page](https://github.com/Connor-Ryan-1998/shigoto/releases) with
its notes. Read them first: they call out anything that needs action.

1. [Back up](#back-up).
2. In `compose.selfhost.yml`, change **both** image tags to the new
   release, for example `:v0.1.0` to `:v0.2.0`. The app and its database image
   are released together.
3. Pull and restart:

   ```bash
   docker compose -f compose.selfhost.yml pull
   docker compose -f compose.selfhost.yml up -d --wait db
   docker compose -f compose.selfhost.yml up -d app
   curl -fsS --retry 10 --retry-connrefused --retry-delay 2 http://127.0.0.1:8080/healthz
   ```

The app updates the database schema when it starts.

## Roll back

Database changes made during an upgrade can't be undone by an older image,
so switching the tag back is not enough. To roll back, put the old tags back
in `compose.selfhost.yml` and [restore](#restore) the backup you took
before upgrading.

## Image tags

| Tag | Changes? | Use it for |
|---|---|---|
| `v0.1.0` | never | Production. Upgrade deliberately. |
| `0.1` | moves to each `0.1.x` patch | App image only; the database image has exact version tags. |
| `sha-<commit>` | never | Running an exact build from `main`. |
| `latest` | every push to `main` | Trying unreleased changes. Not for real data. |
