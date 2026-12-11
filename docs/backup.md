# Backup, restore and organization deletion

## What a backup contains

A backup is one SQLite file with the whole database: every organization and its records, users and their password hashes, sessions, API token digests and the audit history. It also carries the schema version. **Treat it as sensitive.** `backup create` writes it readable only by its owner (mode `0600`); it is not encrypted.

## Creating a backup

The server can keep running:

```sh
docker compose exec timekeepr /timekeepr backup create --output /backups/timekeepr-2027-01-15.sqlite
```

The command copies the database consistently (`VACUUM INTO`), checks the copy (integrity, foreign keys, TimeKeepr tables) and prints its schema version, size and SHA-256. The file must not exist yet. The copy needs as much free space as the database itself. Never copy `timekeepr.db` yourself while the server runs: recent changes live in a second file and the copy can be unusable.

In the [deployment layout](deployment.md), `/backups` is the host directory `./backups`. With the root `compose.yaml`, backups land in the `timekeepr-backups` volume, mounted at `/backups`. Either way they are on the same host as the data, so copy each backup elsewhere. From the volume, copy it to the host first:

```sh
docker compose cp timekeepr:/backups/timekeepr-2027-01-15.sqlite .
```

## Scheduling and retention

Scheduling, off-site storage, encryption and removing old backups are the operator's job.

### Deployment layout

For an installation in `/srv/timekeepr`, as in [deployment.md](deployment.md). `./backups` belongs to user 65532 with mode 0700, so run these as root.

A cron line, in root's crontab (`%` must be escaped in a crontab):

```cron
15 2 * * * cd /srv/timekeepr && docker compose exec -T timekeepr /timekeepr backup create --output /backups/timekeepr-$(date +\%F).sqlite
```

Or a systemd service and timer. `/etc/systemd/system/timekeepr-backup.service` (systemd needs `$$` and `%%` for a literal `$` and `%`):

```ini
[Unit]
Description=Back up TimeKeepr
Requires=docker.service
After=docker.service

[Service]
Type=oneshot
WorkingDirectory=/srv/timekeepr
ExecStart=/bin/sh -c 'docker compose exec -T timekeepr /timekeepr backup create --output /backups/timekeepr-$$(date +%%F).sqlite'
```

`/etc/systemd/system/timekeepr-backup.timer`:

```ini
[Unit]
Description=Back up TimeKeepr daily

[Timer]
OnCalendar=*-*-* 02:15
Persistent=true

[Install]
WantedBy=timers.target
```

Enable it with `systemctl daemon-reload && systemctl enable --now timekeepr-backup.timer`.

Delete backups older than 30 days, pre-upgrade backups included, for example daily from cron:

```sh
find /srv/timekeepr/backups -name 'timekeepr-*.sqlite' -mtime +30 -delete
```

Copy `./backups` off the host, for example with rsync or restic. A backup that exists only on the server is lost with the server.

### Named-volume layout (root `compose.yaml`)

A cron example, run from the directory with `compose.yaml`:

```cron
15 2 * * * cd /srv/timekeepr && docker compose exec -T timekeepr /timekeepr backup create --output /backups/timekeepr-$(date +\%F).sqlite
```

The image has no shell, so use a temporary container to list or remove files in a volume. Compose prefixes volume names with the project name; `docker volume ls` shows yours.

```sh
docker run --rm -v timekeepr_timekeepr-backups:/backups alpine ls -l /backups
docker run --rm -v timekeepr_timekeepr-backups:/backups alpine rm /backups/timekeepr-2027-01-15.sqlite
```

## Restoring

Restoring replaces the whole instance, every organization included. The server must be stopped.

From a backup still in `/backups`:

```sh
docker compose stop timekeepr
docker compose run --rm timekeepr backup restore --input /backups/timekeepr-2027-01-15.sqlite --yes
docker compose start timekeepr
```

From a copy on the host, for example on a new machine:

```sh
docker compose stop timekeepr
docker compose run --rm -T timekeepr backup restore --input - --yes < timekeepr-2027-01-15.sqlite
docker compose start timekeepr
```

Send host copies through standard input. A `0600` file copied back into the container with `docker compose cp` is unreadable for the user TimeKeepr runs as.

On a new machine, create the container once (`docker compose up -d`) before these commands.

Without `--yes`, `restore` shows what it is about to do and asks you to type `restore`.

### What restore does

1. Refuses to run while a server uses the data directory.
2. Checks the backup: integrity, foreign keys, TimeKeepr tables, and a schema version this TimeKeepr supports. A newer backup is refused; upgrade TimeKeepr first.
3. Copies the backup next to the database, upgrades an older schema, revokes **every session and API token** and records the restore in the audit history.
4. Keeps the replaced database as `timekeepr.db.before-restore-<UTC time>` and puts the restored one in its place. A damaged database is kept as it was, together with its `-wal` and `-shm` files.

If it stops during step 4, the message lists the database files that exist. Nothing is deleted. A message that the database is in use means another `timekeepr` command still has it open: finish that command and restore again.

If a restore was interrupted (power loss, a killed container), run it again **before** starting the server. A server that finds no `timekeepr.db` starts an empty instance.

Everyone has to log in again, and tools need new API tokens. The restored data also restores access as it was at the time of the backup: passwords changed, users disabled and memberships removed since then are undone, and organizations deleted since then are back. Review `user list` and `org list` and repeat those changes.

Once you are sure the restore is what you wanted, remove the replaced database (it is just as sensitive as a backup). The commands below are for the root `compose.yaml`, where the data volume is `<project>_timekeepr-data`; in the [deployment layout](deployment.md) it is `timekeepr_data`:

```sh
docker run --rm -v timekeepr_timekeepr-data:/data alpine ls -l /data
docker run --rm -v timekeepr_timekeepr-data:/data alpine rm /data/timekeepr.db.before-restore-20270115T101500Z
```

## Pre-upgrade backups

The server, and a CLI command that finds no server running, back up an existing database automatically before they upgrade its schema, to `TIMEKEEPR_BACKUP_DIR`. If that backup fails, nothing is upgraded. A manual backup with the running version before you change the image is still a good habit. [upgrade.md](upgrade.md) has the full procedure and the rollback.

## Deleting an organization

`org delete` removes one organization permanently. Archive it first, then give a new file for its backup:

```sh
docker compose exec timekeepr /timekeepr org archive example
docker compose exec timekeepr /timekeepr org delete example --backup /backups/before-delete-example.sqlite
```

The command writes and verifies that backup, shows what will be removed and asks you to type the slug (or pass `--confirm example`). If you answer anything else, nothing is deleted and the backup stays. The server can keep running.

It purges the organization's customers, projects, work types, routes, time and mileage entries, memberships, annual hours targets, API tokens and audit history. One audit event remains that records the deletion, with the organization's name, slug and the counts. **Users are not deleted**; they keep their accounts and other memberships.

The data still exists in the backup, in earlier backups and in any replaced database, and remnants can stay in unused space inside the database file. If the data has to be gone, remove those copies too. Restoring a backup made before the deletion brings the organization back.
