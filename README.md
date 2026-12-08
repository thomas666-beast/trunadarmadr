# Trúnaðarmaðr

A federated, self-hosted messaging system. Every organisation runs its own **node**. Nodes find each other by address, pin each other's key fingerprints, and deliver messages directly to one another with no central server.

Everything ships as **one Go binary**: the Go backend, the database migrations and the Vue web interface (embedded in the binary). Data is stored in PostgreSQL.

## Contents

1. [How it works](#1-how-it-works)
2. [Prerequisites](#2-prerequisites)
3. [Fresh-system setup](#3-fresh-system-setup)
4. [Demo: two nodes on one machine](#4-demo-two-nodes-on-one-machine)
5. [Testing the demo](#5-testing-the-demo)
6. [Demo command reference](#6-demo-command-reference)
7. [Production](#7-production)
8. [Reverse proxy examples](#8-reverse-proxy-examples)
9. [Production command reference](#9-production-command-reference)
10. [Configuration reference](#10-configuration-reference)
11. [Automated tests](#11-automated-tests)
12. [Project layout](#12-project-layout)
13. [Security checklist](#13-security-checklist)
14. [Troubleshooting](#14-troubleshooting)
15. [License](#15-license)

---

## 1. How it works

A node runs two network services:

| Service | Purpose | Who connects |
|---------|---------|--------------|
| User API + web UI | Browser access, login, mail, admin pages | Your own users |
| Peer API (TLS 1.3) | Node-to-node delivery and peering | Other nodes |

Each node has its own key pair. The **fingerprint** of its public key identifies it. To exchange mail, two nodes must be **peered**:

1. Admin of node A sends a peering request to node B's peer address.
2. Admin of node B accepts it. The peering becomes **Active**.
3. Both admins compare the fingerprint shown in the Peers table with the one the other admin gave them over a separate channel. If it does not match, **Revoke** the peer.

The fingerprint is optional when requesting a peering. Without it, the node trusts whatever key the address presents on first contact, so you rely on DNS and the other side's certificate.

## 2. Prerequisites

| Tool | Used for |
|------|----------|
| Go (version in `go.mod`) | building the binary |
| Node.js + npm | building the web UI |
| Docker + Docker Compose | PostgreSQL container |
| `make`, `bash`, `sed`, `openssl`, `curl` | the demo and production targets |

The demo and production targets call `docker exec` on a running PostgreSQL container, so Docker is required even for production unless you adapt the targets to your own database.

## 3. Fresh-system setup

Run everything from the repository root.

**Step 1. Create the config file.** The Makefile includes `.env`, so nothing works without it.

```bash
cp .env.example .env
```

**Step 2. Edit `.env`.** Change at least:

- `POSTGRES_PASSWORD`, and the same password inside every `*_DATABASE_URL`
- `TRUNA_KEY_PASSPHRASE`
- `TRUNA_SESSION_SECRET`

The password in `.env` must match `POSTGRES_PASSWORD` in `compose.yml`.

**Step 3. Start PostgreSQL.**

```bash
docker compose up -d postgres
docker compose ps
```

**Step 4. Set the container name.** `POSTGRES_CONTAINER` in `.env` must be the real container name shown by `docker compose ps`. Docker builds that name from the project folder, so it is often not the example value `infra-postgres-1`. Fix it if it differs.

**Step 5. Create the base databases** (main, test and second test database):

```bash
make db-create
make db-list
```

You now have a working database server. Continue with the demo (section 4) or production (section 7).

## 4. Demo: two nodes on one machine

The demo creates independent nodes, each with its own database, config file and keys. A fresh system has **no nodes** until you create them. Replace `alpha` and `beta` with any names matching `^[a-z][a-z0-9_]*$`.

**Step 1. Build the binary and web UI** (the first node builds it automatically if you skip this):

```bash
make demo-build
```

**Step 2. Create the nodes.**

```bash
make demo-node NAME=alpha
make demo-node NAME=beta
```

Each command creates a database `<main database>_demo_<name>`, writes `demo/nodes/<name>.env`, generates one shared self-signed certificate in `demo/tls/` (first run only), runs migrations, creates the node's keys and prints a summary:

```
node alpha ready
  database:    <db>_demo_alpha
  UI:          http://localhost:8080
  peer:        localhost:8443
  fingerprint: <32 hex characters>
```

Ports are assigned automatically. The first node gets UI `8080` and peer `8443`. The second gets UI `8081` and peer `9443`, and so on (UI +1, peer +1000). **Write down each fingerprint.** You will need it for peering.

**Step 3. Create the demo users on each node.**

```bash
make demo-users NAME=alpha
make demo-users NAME=beta
```

| Username | Password | Role |
|----------|----------|------|
| `admin` | `admin-long-password` | admin |
| `user` | `user-long-password` | user |

These are demo-only credentials. Never use them in production.

**Step 4. List the nodes.**

```bash
make demo-list
```

```
alpha: http://127.0.0.1:8080  peer localhost:8443
beta: http://127.0.0.1:8081  peer localhost:9443
```

**Step 5. Run the nodes.** Each node runs in the foreground, so use one terminal per node.

```bash
# terminal 1
make demo-run NAME=alpha

# terminal 2
make demo-run NAME=beta
```

Stop a node with Ctrl+C.

**Step 6. Open the UIs.** `http://localhost:8080` (alpha) and `http://localhost:8081` (beta).

> Browsers share cookies between ports on `localhost`. To stay logged in on both nodes at the same time, use two different browser profiles (or one normal and one private window).

**Show a node's fingerprint again:**

```bash
env -i PATH="$PATH" HOME="$HOME" TRUNA_ENV_FILE="$PWD/demo/nodes/alpha.env" demo/bin/trunadarmadr keys
```

## 5. Testing the demo

Start both nodes (section 4) and follow the steps in order.

**A. Log in.** Open alpha and sign in as `admin` / `admin-long-password`. Do the same on beta in a second profile.

**B. Peer alpha with beta.**

1. On alpha, open **Admin → Peers → Request peering**.
2. Enter beta's address: `localhost:9443`.
3. Paste beta's fingerprint to pin it, or leave the field empty to skip pinning.
4. Click **Send request**.
5. On beta, open **Admin → Peers** and accept the request from alpha.
6. Both Peers tables should show the peering as **Active**.
7. Compare the fingerprint in each table with the one printed by `make demo-node`. They must match.

**C. Send a message.** Sign in as `user` / `user-long-password` on alpha. Write a message to the `user` account on beta. Use the address format shown in the compose form. Beta's node address is `localhost:9443`. Open beta as `user` and check that the message arrived.

**D. Test drafts.** Start a message, leave it unsent and reload the page. The draft should still be in the Drafts folder. Open it, finish it and send it.

**E. Test attachments.** Attach a file to a message, send it and download it on the receiving node. Check that the file is byte-identical, for example with `sha256sum`.

**F. Test folders and paging.** Send more messages than fit on one page and scroll or page through the list.

**G. Test revoke.** On alpha open Peers and click **Revoke** for beta. Send a message again. Delivery should now fail.

**H. Test failures on purpose.**

- Enter a wrong password several times. The account should lock out for a while.
- Request a peering to an address nobody listens on. The request should fail with a clear error.

**Reset and start over:**

```bash
make demo-reset NAME=alpha   # drops the database and env file, recreates the node and users
make demo-drop NAME=alpha    # deletes the node completely
```

`demo-reset` creates a **new** key pair, so the node gets a **new fingerprint**. Peerings must be set up again.

## 6. Demo command reference

All demo targets need `NAME=<name>` except `demo-build` and `demo-list`.

| Command | What it does |
|---------|--------------|
| `make demo-build` | Builds the web UI and the binary into `demo/bin/` |
| `make demo-node NAME=x` | Creates database, env file, keys and runs migrations. Fails if the node exists. |
| `make demo-users NAME=x` | Creates the `admin` and `user` accounts |
| `make demo-run NAME=x` | Runs the node in the foreground |
| `make demo-list` | Lists all demo nodes with UI and peer addresses |
| `make demo-reset NAME=x` | Drop, create and add users again (new keys) |
| `make demo-drop NAME=x` | Drops the node's database and deletes its env file |

Demo files live in `demo/` (`bin/`, `tls/`, `nodes/`) and are generated, so do not commit them.

## 7. Production

Production nodes are created one step at a time. Replace the example values with your own.

Production requires DNS and a reverse proxy because the node itself does not serve public HTTPS.

**Before you start**

- Choose two public names and point DNS for both at your server: `mail.example.com` for the web UI and `peer.example.com` for the peer API.
- Have valid TLS certificates for both names (for example from Let's Encrypt).
- Complete the fresh-system setup (section 3) with strong secrets.

**Step 1. Create the node.**

```bash
make prod-node NAME=main HOST=peer.example.com UIHOST=mail.example.com
```

Optional settings:

| Setting | Default | Meaning |
|---------|---------|---------|
| `UIHOST` | same as `HOST` | Public name of the web UI, saved to `prod/<name>.ui` |
| `UI_PORT` | `8080` | Local port of the web UI |
| `PEER_PORT` | `18443` | Local port of the peer API |
| `PUBLIC_PEER_PORT` | `443` | Public peer port that other nodes use |
| `SRC` | `.env` | File used as the template |

This creates the database `<main database>_main`, generates a loopback certificate, writes `prod/main.env` (permissions `600`, with a random key passphrase), sets `TRUNA_TRUSTED_PROXIES=127.0.0.1`, runs migrations, creates the node keys and prints the fingerprint. `HOST` is the peer name that other nodes use. If you pass `UIHOST`, it is saved to `prod/main.ui`, and `make prod-proxy` shows it as the web UI name. The UI and the peer API listen on `127.0.0.1` only.

**Step 2. Create the first admin.**

```bash
make prod-admin NAME=main ADMIN=alice
```

You are asked for a password (10 to 1024 characters) twice. The prompt repeats until the password is accepted. For scripts you can pass `PASS=...`, but that puts the password in your shell history.

**Step 3. Show the reverse-proxy requirements.**

```bash
make prod-proxy NAME=main
```

**Step 4. Configure the reverse proxy and firewall** (section 8).

**Step 5. Run the node.**

```bash
make prod-run NAME=main            # foreground, Ctrl+C to stop
make prod-run NAME=main BG=1       # background
```

**Step 6. Check it.**

```bash
make prod-status
make prod-logs NAME=main
make prod-stop NAME=main
```

Then open your public address in a browser and sign in as the admin you created.

**Back up** `prod/<name>.env` (it contains the key passphrase and secrets) and the node's database. Without the passphrase the stored keys cannot be read.

**Upgrade**

```bash
git pull
make prod-build
make prod-stop NAME=main
make prod-run NAME=main BG=1
```

Migrations run through `make migrate` or `trunadarmadr migrate`. Check the logs after the restart.

## 8. Reverse proxy examples

The node needs two public entry points. `make prod-proxy` prints the exact addresses for your node:

| Public | Forward to | Requirements |
|--------|-----------|--------------|
| `mail.example.com:443` | `http://127.0.0.1:<UI_PORT>` | Send `Host`, `X-Forwarded-For`, `X-Forwarded-Proto` |
| `peer.example.com:443` | `https://127.0.0.1:<PEER_PORT>` | TLS 1.3. The loopback certificate is self-signed |

Open the public ports in the firewall. Keep the local ports closed to the outside.

**nginx (example, adapt the paths):**

```nginx
server {
    listen 443 ssl;
    server_name mail.example.com;
    ssl_certificate     /etc/letsencrypt/live/mail.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/mail.example.com/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        client_max_body_size 50m;
    }
}

server {
    listen 443 ssl;
    server_name peer.example.com;
    ssl_certificate     /etc/letsencrypt/live/peer.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/peer.example.com/privkey.pem;

    location / {
        proxy_pass https://127.0.0.1:18443;
        proxy_ssl_protocols TLSv1.3;
        proxy_ssl_verify off;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        client_max_body_size 50m;
    }
}
```

Set `client_max_body_size` to at least the attachment limit your node allows.

**Caddy (example):**

```
mail.example.com {
    reverse_proxy 127.0.0.1:8080
}

peer.example.com {
    reverse_proxy https://127.0.0.1:18443 {
        transport http {
            tls_insecure_skip_verify
        }
    }
}
```

**Firewall (ufw example):**

```bash
sudo ufw allow 443/tcp
```

## 9. Production command reference

| Command | What it does |
|---------|--------------|
| `make prod-build` | Builds the binary into `prod/bin/` |
| `make prod-node NAME=x HOST=h` | Creates env, database, keys and migrations |
| `make prod-admin NAME=x ADMIN=u` | Creates the first admin interactively |
| `make prod-proxy NAME=x` | Prints the reverse-proxy and firewall requirements |
| `make prod-run NAME=x [BG=1]` | Runs the node (foreground or background) |
| `make prod-status` | Shows whether each node is running |
| `make prod-logs NAME=x` | Follows the last 50 log lines |
| `make prod-stop NAME=x` | Stops a background node |

Other targets: `make release` builds a stripped binary into `bin/trunadarmadr`. `make web` builds the web UI only. `make migrate` and `make keys` run the matching commands with your root `.env`.

## 10. Configuration reference

Configuration comes from environment variables, usually from an env file (`.env`, `demo/nodes/<name>.env` or `prod/<name>.env`). The demo and production targets copy your root `.env` and override the values below.

| Variable | Meaning |
|----------|---------|
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_HOST`, `POSTGRES_PORT` | PostgreSQL connection for the dev container |
| `POSTGRES_CONTAINER` | Docker container name used by the make targets |
| `TRUNA_DB_NAME` | Main database name |
| `TRUNA_DATABASE_URL` | Connection URL of the node's database |
| `TRUNA_TEST_DB_NAME`, `TRUNA_TEST_DATABASE_URL` | Database for automated tests |
| `TRUNA_TEST_DB_NAME_B`, `TRUNA_TEST_DATABASE_URL_B` | Second test database for two-node tests |
| `TRUNA_NODE_HOSTNAME` | The node's public peer address, `host:port` |
| `TRUNA_PEER_ADDR` | Peer API listen address |
| `TRUNA_USER_ADDR` | UI and user API listen address |
| `TRUNA_ADMIN_ADDR` | Admin listen address |
| `TRUNA_DATA_DIR` | Data directory |
| `TRUNA_KEY_PASSPHRASE` | Passphrase that protects the node's private key |
| `TRUNA_SESSION_SECRET` | Secret for signing sessions |
| `TRUNA_TLS_CERT`, `TRUNA_TLS_KEY` | Certificate and key of the peer API |
| `TRUNA_PEER_CA_FILE` | CA file used to verify other nodes (the demo uses its own certificate) |
| `TRUNA_COOKIE_SECURE` | `true` behind HTTPS, `false` for the plain-HTTP demo |
| `TRUNA_TRUSTED_PROXIES` | Proxy addresses whose forwarded headers are trusted (production sets `127.0.0.1`) |
| `TRUNA_ENV_FILE` | Path of the env file the binary reads |
| `TRUNA_NEW_PASSWORD` | Password passed to `user create` |

## 11. Automated tests

Tests use the databases from `make db-create`.

```bash
make db-create
make test
```

`make test` runs `go test ./... -p 1 -count=1 -v`. Packages run one at a time because they share the test databases.

Frontend tests are the `*.test.js` files in `web/src`. Check `web/package.json` for the test script.

## 12. Project layout

```
cmd/trunadarmadr/     entry point and CLI (serve, migrate, keys, user, peer)
internal/config/      configuration and retention
internal/crypto/      keys, key store, fingerprints
internal/envelope/    message and attachment envelopes
internal/peerapi/     node-to-node API
internal/peering/     peering records and states
internal/store/       PostgreSQL access and SQL migrations
internal/userapi/     user and admin HTTP API
internal/users/       accounts and passwords
internal/webui/       embedded web UI
web/                  Vue 3 + Vite source
demo.mk, product.mk   demo and production make targets
compose.yml           PostgreSQL (and ClickHouse) for development
demo/perf.sh          performance-test helper (setup, migrate, explain, drop)
```

## 13. Security checklist

- Never commit `.env`, `demo/`, `prod/` or `data/`.
- Replace every `change-this-...` and `change-me-...` value.
- The demo users and passphrases are public. Do not use them anywhere real.
- In production keep the local UI and peer ports closed to the outside.
- Pin fingerprints when you can and compare them out of band.
- Back up `prod/<name>.env` and the database. Losing the passphrase makes the keys unrecoverable.
- If a secret was ever committed or shared, rotate it.

## 14. Troubleshooting

| Problem | What to check |
|---------|---------------|
| `.env not found` | Run from the repository root and create `.env` |
| `node x not found` | Create it first with `make demo-node NAME=x` or `make prod-node NAME=x HOST=...` |
| `node x already exists` | Use `demo-reset` (demo) or choose another name |
| `usage: make <target> NAME=<lowercase name>` | Names must match `^[a-z][a-z0-9_]*$` |
| Database or `docker exec` errors | Check `docker compose ps`, `POSTGRES_CONTAINER` and the password |
| Port already in use | Another node is running. Check `make demo-list` or `make prod-status` |
| Login does not stick in the demo | Use separate browser profiles per node |
| Peering fails | Check the address and port, the firewall, and the proxy rule for the peer port |
| Fingerprint does not match | Do not accept it. Revoke and verify with the other admin |
| `node ... already running` | Run `make prod-stop NAME=x` |
| Node exits right after `BG=1` | Read the log with `make prod-logs NAME=x` |

## 15. License

No license has been chosen yet. Add a `LICENSE` file before publishing.
