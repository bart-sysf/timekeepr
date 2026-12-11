# Upgrading

For the layout of [deployment.md](deployment.md). The commands run in the directory with `compose.yaml` and `.env`.

## Before upgrading

Read the release notes of every release between yours and the new one. A new major version means a `breaking:` change; its notes say what you have to do.

A manual [backup](backup.md#creating-a-backup) with the running version, copied off the host, is still a good habit.

## Upgrade

1. Set `TIMEKEEPR_VERSION` in `.env` to the new version.
2. Pull the image and restart:

   ```sh
   docker compose pull
   docker compose up -d
   ```

3. Check that the container is healthy and the logs show no errors:

   ```sh
   docker compose ps
   docker compose logs timekeepr
   ```

## The automatic pre-upgrade backup

A newer release can change the database schema. Before the server, or a CLI command that finds no server running, upgrades an existing database, it writes a verified backup. If that fails, nothing is upgraded. There is no setting to skip it. A new database, and a release without schema changes, get no pre-upgrade backup.

The file is named after the schema versions and the UTC time, for example `timekeepr-pre-upgrade-5-to-6-20270115T021500Z.sqlite`. It lands in `TIMEKEEPR_BACKUP_DIR`, which is `/backups` in the image: the `./backups` directory on the host. The log records `pre-upgrade backup written` with its path and SHA-256.

When the backup fails, the server stops with

```text
database: pre-upgrade backup failed, schema 5 not upgraded to 6: <cause>
```

and Compose keeps restarting it. Your data is unchanged. Fix the cause: `./backups` must be writable for user 65532 and have free space for a copy of the database. A cause ending in `permission denied` usually means the directory belongs to root, as when Docker created it itself.

```sh
install -d -m 0700 -o 65532 -g 65532 backups
df -h backups
docker compose up -d
```

## Rolling back

To return to the previous version, restore the pre-upgrade backup with that version. **Work registered after the upgrade is lost**, and restoring revokes every session and API token: everyone logs in again and tools need new tokens. See [what restore does](backup.md#what-restore-does).

1. Set `TIMEKEEPR_VERSION` in `.env` back to the previous version.
2. Stop the server, restore the file and start again:

   ```sh
   docker compose stop timekeepr
   docker compose run --rm timekeepr backup restore --input /backups/<pre-upgrade file> --yes
   docker compose up -d
   ```

If the upgrade changed no schema there is no pre-upgrade backup, and setting the previous version and running `docker compose up -d` is enough.

Downgrading across a schema change without a restore is refused: an older TimeKeepr does not start on a newer schema.

## Cleaning up

Once you have confirmed the upgrade, remove old pre-upgrade backups from `./backups`. They are as sensitive as the database. If you prune backups [by age](backup.md#scheduling-and-retention), that covers them too.
