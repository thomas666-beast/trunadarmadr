# Production nodes, one step at a time. Run from the repo root.
SHELL := bash
.SHELLFLAGS := -euo pipefail -c
.ONESHELL:
.SILENT:
.RECIPEPREFIX := >
.PHONY: prod-build prod-node prod-admin prod-run prod-stop prod-status prod-logs prod-proxy

SRC ?= .env
UI_PORT ?= 8080
PEER_PORT ?= 18443
PUBLIC_PEER_PORT ?= 443
PDIR := $(CURDIR)/prod
PBIN := $(PDIR)/bin/trunadarmadr
PCHECK = [[ "$(NAME)" =~ ^[a-z][a-z0-9_]*$$ ]] || { echo "usage: make <target> NAME=<lowercase name>"; exit 1; }
PEXISTS = [ -f $(PDIR)/$(NAME).env ] || { echo "node $(NAME) not found: make prod-node NAME=$(NAME) ..."; exit 1; }
PLOAD = [ -f $(SRC) ] || { echo "$(SRC) not found"; exit 1; }; get() { grep "^$$1=" $(SRC) | head -1 | cut -d= -f2-; }; C=$$(get POSTGRES_CONTAINER); U=$$(get POSTGRES_USER); D=$$(get TRUNA_DATABASE_URL | sed -E 's|^.*/([^/?]+)(\?.*)?$$|\1|')
PRUN = env -i PATH="$$PATH" HOME="$$HOME" TRUNA_ENV_FILE=$(PDIR)/$(NAME).env

prod-build:
> mkdir -p $(PDIR)/bin
> out=$$( { { [ -d web/node_modules ] || (cd web && npm ci); } && (cd web && npm run build) && touch internal/webui/dist/.gitkeep && go build -o $(PBIN) ./cmd/trunadarmadr; } 2>&1 ) || { echo "$$out"; exit 1; }
> echo "built $(PBIN)"

# Step 1: env + database + migrate
prod-node:
> $(PCHECK)
> $(PLOAD)
> [ -n "$(HOST)" ] || { echo "usage: make prod-node NAME=x HOST=peer.example.com [UIHOST=mail.example.com] [UI_PORT=8080] [PEER_PORT=18443] [PUBLIC_PEER_PORT=443] [SRC=.env]"; exit 1; }
> [ ! -f $(PDIR)/$(NAME).env ] || { echo "node $(NAME) already exists"; exit 1; }
> [ -x $(PBIN) ] || $(MAKE) --no-print-directory prod-build
> t=$(PDIR)/tls/$(NAME); mkdir -p $$t; chmod 700 $(PDIR) $$t
> if [ ! -f $$t/cert.pem ]; then
>   openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 3650 -keyout $$t/key.pem -out $$t/cert.pem -subj "/CN=localhost" -addext "subjectAltName=DNS:localhost,IP:127.0.0.1" 2>/dev/null
>   chmod 600 $$t/key.pem
> fi
> db="$${D}_$(NAME)"; pass=$$(openssl rand -hex 32)
> echo "SELECT 'CREATE DATABASE $$db' WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname='$$db')\\gexec" | docker exec -i $$C psql -U $$U -d postgres -v ON_ERROR_STOP=1 >/dev/null
> args=(-e "s|^TRUNA_TLS_CERT=.*|TRUNA_TLS_CERT=$$t/cert.pem|" -e "s|^TRUNA_TLS_KEY=.*|TRUNA_TLS_KEY=$$t/key.pem|" -e "s|^TRUNA_PEER_CA_FILE=.*|TRUNA_PEER_CA_FILE=|" -e "s|^TRUNA_COOKIE_SECURE=.*|TRUNA_COOKIE_SECURE=true|" -e "s|^TRUNA_NODE_HOSTNAME=.*|TRUNA_NODE_HOSTNAME=$(HOST):$(PUBLIC_PEER_PORT)|" -e "s|^TRUNA_PEER_ADDR=.*|TRUNA_PEER_ADDR=127.0.0.1:$(PEER_PORT)|" -e "s|^TRUNA_USER_ADDR=.*|TRUNA_USER_ADDR=127.0.0.1:$(UI_PORT)|" -e "s|^TRUNA_KEY_PASSPHRASE=.*|TRUNA_KEY_PASSPHRASE=$$pass|")
> sed "$${args[@]}" $(SRC) > $(PDIR)/$(NAME).env
> sed -i '/^TRUNA_TRUSTED_PROXIES=/d' $(PDIR)/$(NAME).env
> echo "TRUNA_TRUSTED_PROXIES=127.0.0.1" >> $(PDIR)/$(NAME).env
> sed -E -i "s|^(TRUNA_DATABASE_URL=.*/)$$D(\?.*)?\$$|\1$$db\2|" $(PDIR)/$(NAME).env
> chmod 600 $(PDIR)/$(NAME).env
> [ -z "$(UIHOST)" ] || echo "$(UIHOST)" > $(PDIR)/$(NAME).ui
> grep -Eq "^TRUNA_DATABASE_URL=.*/$$db(\?|\$$)" $(PDIR)/$(NAME).env || { echo "database name not set in env"; exit 1; }
> mout=$$($(PRUN) $(PBIN) migrate 2>&1) || { echo "$$mout"; exit 1; }
> kout=$$($(PRUN) $(PBIN) keys 2>&1) || { echo "$$kout"; exit 1; }
> fp=$$(echo "$$kout" | sed -n 's/^fingerprint: *//p')
> echo "node $(NAME) ready"
> echo "  database:    $$db"
> echo "  env file:    $(PDIR)/$(NAME).env (secret, back it up)"
> echo "  UI:          127.0.0.1:$(UI_PORT) (local only)"
> echo "  peer:        127.0.0.1:$(PEER_PORT) (local only), public address $(HOST):$(PUBLIC_PEER_PORT)"
> echo "  fingerprint: $$fp"
> echo "next: make prod-proxy NAME=$(NAME)   (nginx config for this node)"

# Step 2: first admin (prompts again until the password is accepted)
prod-admin:
> $(PCHECK)
> $(PEXISTS)
> [[ "$(ADMIN)" =~ ^[a-z][a-z0-9_.-]*$$ ]] || { echo "usage: make prod-admin NAME=x ADMIN=username [PASS=...]"; exit 1; }
> pw="$(PASS)"
> while true; do
>   if [ -z "$$pw" ]; then
>     read -rs -p "password for $(ADMIN) (10-1024 characters): " pw; echo
>     read -rs -p "repeat password: " pw2; echo
>     if [ "$$pw" != "$$pw2" ]; then echo "passwords differ, try again"; pw=""; continue; fi
>   fi
>   if [ $${#pw} -lt 10 ] || [ $${#pw} -gt 1024 ]; then
>     echo "password must be 10-1024 characters"
>     if [ -n "$(PASS)" ]; then exit 1; fi
>     pw=""; continue
>   fi
>   if out=$$($(PRUN) TRUNA_NEW_PASSWORD="$$pw" $(PBIN) user create "$(ADMIN)" admin 2>&1); then
>     echo "admin $(ADMIN) created"; break
>   fi
>   msg=$$(echo "$$out" | tail -n 1); echo "$$msg"
>   if [ -n "$(PASS)" ] || [[ "$$msg" != *"password"* ]]; then exit 1; fi
>   pw=""
> done

prod-proxy:
> $(PCHECK)
> $(PEXISTS)
> e=$(PDIR)/$(NAME).env
> nh=$$(grep '^TRUNA_NODE_HOSTNAME=' $$e | cut -d= -f2); host=$${nh%:*}; pub=$${nh##*:}; [[ "$$nh" == *:* ]] || pub=443
> uihost=$$(cat $(PDIR)/$(NAME).ui 2>/dev/null || echo "$$host")
> ui=$$(grep '^TRUNA_USER_ADDR=' $$e | cut -d= -f2); peer=$$(grep '^TRUNA_PEER_ADDR=' $$e | cut -d= -f2)
> echo ""
> echo "REVERSE PROXY REQUIRED. This node does not serve HTTPS to the public itself."
> echo "The server admin must configure nginx, Caddy or another reverse proxy with valid certificates for these names:"
> echo "  - $$uihost:443 -> http://$$ui    (web UI; send Host, X-Forwarded-For, X-Forwarded-Proto)"
> echo "  - $$host:$$pub -> https://$$peer (peer API; TLS 1.3, loopback certificate is self-signed)"
> echo "Open port 443 in the firewall$$([ "$$pub" = 443 ] || echo " and $$pub"). Keep ports $${ui##*:} and $${peer##*:} closed (localhost only)."
> echo ""

# Step 3: run (foreground, or BG=1 for background)
prod-run:
> $(PCHECK)
> $(PEXISTS)
> if [ -f $(PDIR)/$(NAME).pid ] && kill -0 $$(cat $(PDIR)/$(NAME).pid) 2>/dev/null; then echo "node $(NAME) already running (pid $$(cat $(PDIR)/$(NAME).pid))"; exit 1; fi
> $(MAKE) --no-print-directory prod-proxy NAME=$(NAME)
> if [ "$(BG)" = "1" ]; then
>   nohup $(PRUN) $(PBIN) serve </dev/null >> $(PDIR)/$(NAME).log 2>&1 &
>   echo $$! > $(PDIR)/$(NAME).pid
>   sleep 1
>   kill -0 $$(cat $(PDIR)/$(NAME).pid) 2>/dev/null || { rm -f $(PDIR)/$(NAME).pid; tail -n 20 $(PDIR)/$(NAME).log; exit 1; }
>   echo "node $(NAME) running in background (pid $$(cat $(PDIR)/$(NAME).pid)); logs: make prod-logs NAME=$(NAME); stop: make prod-stop NAME=$(NAME)"
> else
>   echo "node $(NAME) running in this terminal (Ctrl+C to stop)"
>   $(PRUN) $(PBIN) serve
> fi

prod-stop:
> $(PCHECK)
> f=$(PDIR)/$(NAME).pid
> if [ -f $$f ] && kill -0 $$(cat $$f) 2>/dev/null; then kill $$(cat $$f); rm -f $$f; echo "node $(NAME) stopped"; else rm -f $$f; echo "node $(NAME) is not running"; fi

prod-status:
> for f in $(PDIR)/*.env; do if [ -f "$$f" ]; then n=$$(basename $$f .env); if [ -f $(PDIR)/$$n.pid ] && kill -0 $$(cat $(PDIR)/$$n.pid) 2>/dev/null; then s="running pid $$(cat $(PDIR)/$$n.pid)"; else s="stopped"; fi; echo "$$n: $$s  UI $$(grep '^TRUNA_USER_ADDR=' $$f | cut -d= -f2)  peer $$(grep '^TRUNA_NODE_HOSTNAME=' $$f | cut -d= -f2)"; fi; done

prod-logs:
> $(PCHECK)
> tail -n 50 -f $(PDIR)/$(NAME).log
