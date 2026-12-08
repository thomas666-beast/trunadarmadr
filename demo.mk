# Demo nodes, one step at a time. Run from the repo root.
SHELL := bash
.SHELLFLAGS := -euo pipefail -c
.ONESHELL:
.SILENT:
.RECIPEPREFIX := >
.PHONY: demo-build demo-node demo-users demo-run demo-drop demo-reset demo-list

DEMO := $(CURDIR)/demo
NODES := $(DEMO)/nodes
BIN := $(DEMO)/bin/trunadarmadr
CHECK = [[ "$(NAME)" =~ ^[a-z][a-z0-9_]*$$ ]] || { echo "usage: make <target> NAME=<lowercase name>"; exit 1; }
EXISTS = [ -f $(NODES)/$(NAME).env ] || { echo "node $(NAME) not found: make demo-node NAME=$(NAME)"; exit 1; }
LOAD = [ -f .env ] || { echo ".env not found"; exit 1; }; get() { grep "^$$1=" .env | head -1 | cut -d= -f2-; }; C=$$(get POSTGRES_CONTAINER); U=$$(get POSTGRES_USER); D=$$(get TRUNA_DATABASE_URL | sed -E 's|^.*/([^/?]+)(\?.*)?$$|\1|')
RUN = env -i PATH="$$PATH" HOME="$$HOME" TRUNA_ENV_FILE=$(NODES)/$(NAME).env

demo-build:
> mkdir -p $(DEMO)/bin
> out=$$( { { [ -d web/node_modules ] || (cd web && npm ci); } && (cd web && npm run build) && touch internal/webui/dist/.gitkeep && go build -o $(BIN) ./cmd/trunadarmadr; } 2>&1 ) || { echo "$$out"; exit 1; }
> echo "built demo binary"

demo-node:
> $(CHECK)
> $(LOAD)
> [ ! -f $(NODES)/$(NAME).env ] || { echo "node $(NAME) already exists (make demo-reset NAME=$(NAME))"; exit 1; }
> [ -x $(BIN) ] || $(MAKE) --no-print-directory demo-build
> mkdir -p $(NODES) $(DEMO)/tls
> if [ ! -f $(DEMO)/tls/cert.pem ]; then
>   openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 365 -keyout $(DEMO)/tls/key.pem -out $(DEMO)/tls/cert.pem -subj "/CN=localhost" -addext "subjectAltName=DNS:localhost,IP:127.0.0.1" 2>/dev/null
> fi
> idx=1
> while grep -qs "^TRUNA_USER_ADDR=127.0.0.1:$$((8079+idx))$$" $(NODES)/*.env; do idx=$$((idx+1)); done
> peer=$$((8443 + 1000*(idx-1))); ui=$$((8079 + idx)); db="$${D}_demo_$(NAME)"
> echo "SELECT 'CREATE DATABASE $$db' WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname='$$db')\\gexec" | docker exec -i $$C psql -U $$U -d postgres -v ON_ERROR_STOP=1 >/dev/null
> args=(-e "s|^TRUNA_TLS_CERT=.*|TRUNA_TLS_CERT=$(DEMO)/tls/cert.pem|" -e "s|^TRUNA_TLS_KEY=.*|TRUNA_TLS_KEY=$(DEMO)/tls/key.pem|" -e "s|^TRUNA_PEER_CA_FILE=.*|TRUNA_PEER_CA_FILE=$(DEMO)/tls/cert.pem|" -e "s|^TRUNA_COOKIE_SECURE=.*|TRUNA_COOKIE_SECURE=false|" -e "s|^TRUNA_NODE_HOSTNAME=.*|TRUNA_NODE_HOSTNAME=localhost:$$peer|" -e "s|^TRUNA_PEER_ADDR=.*|TRUNA_PEER_ADDR=:$$peer|" -e "s|^TRUNA_USER_ADDR=.*|TRUNA_USER_ADDR=127.0.0.1:$$ui|" -e "s|^TRUNA_KEY_PASSPHRASE=.*|TRUNA_KEY_PASSPHRASE=demo-$(NAME)-passphrase|")
> sed "$${args[@]}" .env > $(NODES)/$(NAME).env
> sed -E -i "s|^(TRUNA_DATABASE_URL=.*/)$$D(\?.*)?\$$|\1$$db\2|" $(NODES)/$(NAME).env
> grep -Eq "^TRUNA_DATABASE_URL=.*/$$db(\?|\$$)" $(NODES)/$(NAME).env || { echo "database name not set in env"; exit 1; }
> mout=$$($(RUN) $(BIN) migrate 2>&1) || { echo "$$mout"; exit 1; }
> kout=$$($(RUN) $(BIN) keys 2>&1) || { echo "$$kout"; exit 1; }
> fp=$$(echo "$$kout" | sed -n 's/^fingerprint: *//p')
> echo "node $(NAME) ready"
> echo "  database:    $$db"
> echo "  UI:         http://localhost:$$ui"
> echo "  peer:       localhost:$$peer"
> echo "  fingerprint: $$fp"

demo-users:
> $(CHECK)
> $(EXISTS)
> mk() { if out=$$($(RUN) TRUNA_NEW_PASSWORD="$$2" $(BIN) user create "$$1" "$$3" 2>&1); then echo "created $$1 / $$2 ($$3)"; else echo "$$1: $$(echo "$$out" | tail -n 1)"; fi; }
> mk admin admin-long-password admin
> mk user user-long-password user

demo-run:
> $(CHECK)
> $(EXISTS)
> echo "node $(NAME): http://$$(grep '^TRUNA_USER_ADDR=' $(NODES)/$(NAME).env | cut -d= -f2)  (Ctrl+C to stop)"
> $(RUN) $(BIN) serve

demo-list:
> for f in $(NODES)/*.env; do if [ -f "$$f" ]; then echo "$$(basename $$f .env): http://$$(grep '^TRUNA_USER_ADDR=' $$f | cut -d= -f2)  peer $$(grep '^TRUNA_NODE_HOSTNAME=' $$f | cut -d= -f2)"; fi; done

demo-drop:
> $(CHECK)
> $(LOAD)
> docker exec -i $$C psql -U $$U -d postgres -c "DROP DATABASE IF EXISTS \"$${D}_demo_$(NAME)\" WITH (FORCE)" >/dev/null
> rm -f $(NODES)/$(NAME).env
> echo "node $(NAME) deleted"

demo-reset:
> $(CHECK)
> $(MAKE) --no-print-directory demo-drop demo-node demo-users NAME=$(NAME)
