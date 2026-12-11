# Deployment

Run a released TimeKeepr image on your own server with Docker Compose and SQLite, from an empty server to the first login.

## Requirements

- A Linux server (x86-64) with Docker Engine and the Compose plugin.
- A DNS name for TimeKeepr.
- A reverse proxy that terminates TLS, or a private overlay network that does.
- A local disk for the database, never a network filesystem.

## Install

Run the commands in this guide as root, for example in a `sudo -i` shell. Putting `sudo` in front of a single command is not enough where it redirects a file.

Create a directory for the installation and download the two files for the release you run:

```sh
mkdir -p /srv/timekeepr
cd /srv/timekeepr
curl -fsSLO https://raw.githubusercontent.com/bart-sysf/timekeepr/v<version>/deploy/compose/compose.yaml
curl -fsSL -o .env https://raw.githubusercontent.com/bart-sysf/timekeepr/v<version>/deploy/compose/.env.example
```

The Git tag has a leading `v` (`v1.12.0`), but `TIMEKEEPR_VERSION` and the image tag do not (`1.12.0`). These files exist only from the first release that contains them; pick that release or a later one.

Create the backup directory:

```sh
install -d -m 0700 -o 65532 -g 65532 backups
```

The image runs as user and group 65532, so that user must be able to write there. A directory that Docker creates itself is owned by root, and TimeKeepr could not write its backups to it.

Fill in `.env`:

- `TIMEKEEPR_VERSION`: the release to run, without the `v`.
- `TIMEKEEPR_EXTERNAL_ORIGIN`: the `https://` address people type in the browser.
- `TIMEKEEPR_BIND`: the host address and port for TimeKeepr. Keep a loopback address.
- `TIMEKEEPR_SUBNET`: the compose network. Change it only when it collides with a network you use, and change `TIMEKEEPR_TRUSTED_PROXIES` with it.
- `TIMEKEEPR_TRUSTED_PROXIES`: see [Reverse proxy](#reverse-proxy).
- `TIMEKEEPR_LOG_LEVEL`: `debug`, `info`, `warn` or `error`.

Only the external origin, the trusted proxies and the log level reach the container. To change another [setting](../README.md#configuration), add it under `environment` in a `compose.override.yaml` next to `compose.yaml`.

Start TimeKeepr and check that it reports `healthy`, which takes about half a minute:

```sh
docker compose up -d
docker compose ps
```

## First owner, organization and member

Create the owner, an organization and its first member (see [administration.md](administration.md) for every command). `--password-stdin` reads the password from the first line of standard input; without it the command asks twice on a terminal.

```sh
docker compose exec timekeepr /timekeepr admin init --username owner --display-name "Olivia Owner"
printf '%s\n' "$PASSWORD" | docker compose exec -T timekeepr /timekeepr user create --username alice --display-name "Alice Example" --password-stdin
docker compose exec timekeepr /timekeepr org create --name "Example Company" --slug example --timezone Europe/Amsterdam
docker compose exec timekeepr /timekeepr org add-user example alice
```

Once a reverse proxy or overlay network is in place (below), open your external origin and log in.

## Reverse proxy

`TIMEKEEPR_EXTERNAL_ORIGIN` must be the public `https` address, exactly as people type it. TimeKeepr compares it with the browser's `Origin` header on every change, marks the session cookie `Secure` because of it, and answers `/mcp` only for its host name. For the same reasons the proxy must pass the `Host` and `Origin` headers through unchanged.

**Trusted proxies.** Login attempts and failed API token attempts are limited per client address. TimeKeepr reads that address from `X-Forwarded-For` only when the connection comes from an address in `TIMEKEEPR_TRUSTED_PROXIES`. A proxy on the same host connects to the published port and reaches TimeKeepr from the compose network's gateway, so `.env.example` trusts `172.16.240.0/24`. This is safe only while `TIMEKEEPR_BIND` is a loopback address. With any other bind, clear `TIMEKEEPR_TRUSTED_PROXIES` or list only the proxy's own address, because anyone who reaches a trusted address could invent client addresses. See [security.md](security.md#trusted-proxies).

### Caddy

Caddy installed on the host, in `/etc/caddy/Caddyfile`. It obtains the certificate itself, passes `Host` through and sets `X-Forwarded-For`:

```caddyfile
timekeepr.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

### nginx

nginx installed on the host. The certificate lines come from your certificate tooling. Buffering is off for `/mcp`, so streamed responses pass through at once:

```nginx
server {
    listen 443 ssl;
    server_name timekeepr.example.com;
    # ssl_certificate and ssl_certificate_key from your certificate tooling

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto https;
    }
    location /mcp {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto https;
        proxy_buffering off;
    }
}
```

### Traefik

For a Traefik that already runs in Docker on an external network named `proxy`, add `/srv/timekeepr/compose.override.yaml`. Compose merges it with `compose.yaml` automatically. `websecure` and `letsencrypt` stand for your own entrypoint and certificate resolver names.

```yaml
services:
  timekeepr:
    networks: [default, proxy]
    labels:
      - traefik.enable=true
      - traefik.docker.network=proxy
      - traefik.http.routers.timekeepr.rule=Host(`timekeepr.example.com`)
      - traefik.http.routers.timekeepr.entrypoints=websecure
      - traefik.http.routers.timekeepr.tls.certresolver=letsencrypt
      - traefik.http.services.timekeepr.loadbalancer.server.port=8080
networks:
  proxy:
    external: true
```

Traefik now reaches TimeKeepr over the `proxy` network, so add its subnet to `TIMEKEEPR_TRUSTED_PROXIES`, after the compose subnet and separated by a comma. Every container on that network is then trusted.

```sh
docker network inspect proxy --format '{{(index .IPAM.Config 0).Subnet}}'
```

## Private overlay network

Instead of a public reverse proxy, a private overlay network can terminate TLS on the server, for example Tailscale Serve:

```sh
tailscale serve --bg 8080
```

Set `TIMEKEEPR_EXTERNAL_ORIGIN` to the overlay's `https` name for the server and keep the loopback bind. Login limits need the client address: if the overlay sends no `X-Forwarded-For` header, every login counts against one client address.

## Moving from the root `compose.yaml`

An installation that runs the `compose.yaml` from the repository root keeps its data in the volume `<project>_timekeepr-data`. The deployment layout uses the volume `timekeepr_data`, so it does not see that data: a new volume starts an empty instance. Move the data with a backup, and move to a release at least as new as the version you run.

1. With the old file, make a backup:

   ```sh
   docker compose exec timekeepr /timekeepr backup create --output /backups/move.sqlite
   ```

2. Copy it to the host:

   ```sh
   docker compose cp timekeepr:/backups/move.sqlite .
   ```

3. Stop the old installation. Leave out `-v`, so the old volumes stay:

   ```sh
   docker compose down
   ```

4. Set up the new layout as in [Install](#install), in the same or another directory, and run `docker compose up -d`.
5. Restore the backup into it (give the path to `move.sqlite` if you changed directory):

   ```sh
   docker compose stop timekeepr
   docker compose run --rm -T timekeepr backup restore --input - --yes < move.sqlite
   ```

6. Start it again:

   ```sh
   docker compose up -d
   ```

Everyone logs in again, and tools need new API tokens. Remove the old volumes only after you have checked the data.

## Operations

- **Logs:** `docker compose logs timekeepr` (add `-f` to follow).
- **Health:** `docker compose ps` shows the container's health check. `GET /healthz` answers while the process serves HTTP and `GET /readyz` while the database answers.
- **Restarts:** the container restarts after a crash or a reboot unless you stopped it. On stop, the server finishes requests in flight for up to 15 seconds; `compose.yaml` gives it a stop grace period of 30 seconds.
- **Commands:** run the [administration commands](administration.md) with `docker compose exec timekeepr /timekeepr …`.
- **Data:** the database lives in the `timekeepr_data` volume, mounted at `/data`. Backups are in `./backups`, mounted at `/backups`.
- **Backups:** set up scheduling and copies off the host as described in [backup.md](backup.md#scheduling-and-retention).
- **Upgrades:** follow [upgrade.md](upgrade.md).
