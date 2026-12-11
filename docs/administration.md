# Administration

TimeKeepr has no administration screen and no HTTP route that creates or changes users, organizations or memberships. The operator uses the `timekeepr` command, on the host or inside the container:

```sh
docker compose exec timekeepr /timekeepr user list
```

All commands read the usual `TIMEKEEPR_*` environment variables (only `TIMEKEEPR_DATA_DIR` and `TIMEKEEPR_BACKUP_DIR` matter) and print `timekeepr: <message>` on standard error when they fail. Exit codes: `0` success, `1` a rule or runtime failure, `2` a usage error (unknown command or flag, missing argument).

A command run while no server is running upgrades an older database first, after writing a [pre-upgrade backup](upgrade.md#the-automatic-pre-upgrade-backup).

Every command that changes data writes an audit event in the same transaction (`backup create` writes its event after the copy). Events are only recorded; there is no way to browse them yet.

## Passwords

`admin init`, `user create` and `user set-password` take a password in one of two ways:

- **Terminal prompt.** The command asks `Password: ` and `Repeat password: ` without echo. This needs a terminal (`docker compose exec` gives you one; add `-T` when piping a password).
- **`--password-stdin`.** The password is the first line of standard input, without its trailing newline. There is no confirmation prompt. Use this in scripts: `printf '%s\n' "$PASSWORD" | timekeepr user create ... --password-stdin`.

A password is valid UTF-8, at least 12 characters and at most 256 bytes. There is no `--password` flag, because a password on the command line shows up in process lists and shell history. No account has a default password.

## Commands

| Command | What it does |
|---|---|
| `admin init --username U --display-name NAME [--password-stdin]` | Creates the single owner account. Fails when an owner already exists. |
| `user create --username U --display-name NAME [--password-stdin]` | Creates an enabled user who can log in at once. Usernames are stored in lowercase: `Alice` and `alice` are the same account. |
| `user list` | Lists users with owner flag, status and active organizations. |
| `user set-password U [--password-stdin]` | Replaces the password and revokes all of the user's sessions and API tokens. |
| `user disable U` / `user enable U` | Disables or enables an account. Disabling revokes all sessions and API tokens. The owner cannot be disabled. |
| `user delete U` | Deletes an account that has no history: not the owner, no membership (active or removed), no session and no audit event as actor. Otherwise disable the account. |
| `org create --name NAME --slug S --timezone TZ` | Creates an organization. The slug is 1–40 characters of `a-z`, `0-9` and hyphens, not starting or ending with a hyphen. The timezone is an IANA name such as `Europe/Amsterdam`. |
| `org list` | Lists organizations with their status and active member count. |
| `org members S` | Lists the active members of an organization. |
| `org archive S` / `org restore S` | Archives or restores an organization. Archived organizations stay visible to their members but cannot get new members. |
| `org add-user S U` / `org remove-user S U` | Adds a user to an organization (reactivating a removed membership), or removes the membership and revokes the user's API tokens of that organization. |
| `org delete S --backup FILE [--confirm S]` | Permanently removes an archived organization and its data, after writing and verifying a backup to the new file `FILE`. Asks for the slug unless `--confirm` gives it. Users stay. |
| `backup create --output FILE` | Writes a verified copy of the database to the new file `FILE`, also while the server runs. |
| `backup restore --input FILE\|- [--yes]` | Replaces the database with a backup (`-` reads it from standard input and needs `--yes`). The server must be stopped. Revokes all sessions and API tokens and keeps the replaced database. |

[Backup, restore and organization deletion](backup.md) describes these three in full.

Commands that find the object already in the wanted state (disable a disabled user, add a current member) exit `0`, say so and change nothing.

The commands that revoke access say how much they revoked:

```text
password set for alice; 2 sessions and 1 API token revoked
disabled user alice; 2 sessions and 1 API token revoked
removed alice from example; 1 API token revoked
restored FILE; previous database kept as P; 3 sessions and 2 API tokens revoked
```

These are the answers of `user set-password`, `user disable`, `org remove-user` and `backup restore`. Revoked tokens do not come back; the member creates new ones. See [API tokens](security.md#api-tokens).

Removing a membership does not end the user's sessions. The next request for that organization fails with "not found", while the user's other organizations keep working. Disabling a user or setting a new password ends all their sessions.

## Running the CLI next to a running server

The server holds a lock on the data directory. When the lock is free, the CLI takes it for the duration of one command and migrates the database like the server would. When a server holds it, the CLI opens the database without the lock, provided the database exists and its schema version equals the version this binary expects. Otherwise it stops with `database schema version <db> does not match this binary (<newest>); run the same TimeKeepr version as the server`. A change made by the CLI is visible to the server on its next request.

Inside a container this means `docker compose exec`, which runs the same binary as the server. If you start the server at the very moment a CLI command holds the lock, the server stops with the message that another server uses the data directory; start it again.

## Owner recovery

Owner recovery: if the owner has lost the password, an operator with access to the data directory runs

```sh
timekeepr user set-password <owner username>
```

This replaces the password and revokes the owner's sessions. There is no other recovery path and no security question; whoever controls the host controls the instance. If the owner's username is also forgotten, `timekeepr user list` shows it in the OWNER column.
