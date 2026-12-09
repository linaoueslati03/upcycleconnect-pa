#!/usr/bin/env bash
set -euo pipefail

SERVER_NAME="${SERVER_NAME:-192.168.100.10}"
APP_DIR="${APP_DIR:-/opt/upcycleconnect}"
MODE_BASE="${MODE_BASE:-demo}"
BASE_VIDE_NOM="${BASE_VIDE_NOM:-upcycleconnect_vide}"
SSL_DIR="${SSL_DIR:-/etc/ssl/upcycleconnect}"
SRC_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

etape() { echo -e "\n\033[1;34m[$1]\033[0m $2"; }
fail()  { echo -e "\033[1;31m[ERREUR]\033[0m $1" >&2; exit 1; }

demander_secret() {
    local nom="$1" valeur="${!1:-}"
    if [[ -z "$valeur" && -t 0 ]]; then
        read -rsp "$2 (Entrée pour laisser vide) : " valeur
        echo
    fi
    printf -v "$nom" '%s' "$valeur"
}

[[ $EUID -eq 0 ]] || fail "Lance ce script avec sudo."
[[ "$MODE_BASE" == "demo" || "$MODE_BASE" == "vide" ]] || fail "MODE_BASE doit valoir demo ou vide."
for f in docker-compose.yml api/Dockerfile db/migrer.sh deploy/nginx/upcycleconnect.conf; do
    [[ -e "$SRC_DIR/$f" ]] || fail "Fichier introuvable : $f (lance le script depuis le projet complet)."
done
command -v apt-get >/dev/null || fail "Ce script est prévu pour Ubuntu/Debian (apt)."

etape "1/7" "Installation des dépendances (Docker, Compose, Nginx, OpenSSL)"
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq ca-certificates curl openssl rsync nginx docker.io
docker compose version >/dev/null 2>&1 \
    || apt-get install -y -qq docker-compose-v2 \
    || apt-get install -y -qq docker-compose-plugin \
    || true
docker compose version >/dev/null 2>&1 || fail "Docker Compose v2 introuvable : installe-le puis relance."
systemctl enable --now docker >/dev/null

etape "2/7" "Copie du projet vers ${APP_DIR}"
mkdir -p "$APP_DIR"
if [[ "$SRC_DIR" != "$APP_DIR" ]]; then
    rsync -a --exclude '.git' --exclude '.env' --exclude '__MACOSX' --exclude '.DS_Store' \
          --exclude 'node_modules' "$SRC_DIR/" "$APP_DIR/"
fi

etape "3/7" "Fichier .env"
ENV_FILE="$APP_DIR/.env"
if [[ -f "$ENV_FILE" ]]; then
    echo "  .env existant conservé (seule FRONTEND_URL est mise à jour)."
    sed -i "s|^FRONTEND_URL=.*|FRONTEND_URL=https://${SERVER_NAME}|" "$ENV_FILE"
else
    volumes="$(docker volume ls -q)"
    if grep -q '_pgdata$' <<<"$volumes"; then
        fail "Une base PostgreSQL existe déjà mais le .env est absent : remets l'ancien .env dans ${APP_DIR}."
    fi
    ONESIGNAL_APP_ID="${ONESIGNAL_APP_ID:-$(grep '^ONESIGNAL_APP_ID=' "$APP_DIR/.env.example" | cut -d= -f2-)}"
    demander_secret ONESIGNAL_REST_API_KEY "Clé REST OneSignal"
    demander_secret STRIPE_SECRET_KEY "Clé secrète Stripe (sk_...)"
    demander_secret STRIPE_WEBHOOK_SECRET "Secret du webhook Stripe (whsec_...)"
    umask 077
    cat > "$ENV_FILE" <<ENV
DB_USER=postgres
DB_PASSWORD=$(openssl rand -hex 16)
DB_NAME=upcycleconnect
ONESIGNAL_APP_ID=${ONESIGNAL_APP_ID}
ONESIGNAL_REST_API_KEY=${ONESIGNAL_REST_API_KEY}
STRIPE_SECRET_KEY=${STRIPE_SECRET_KEY}
STRIPE_WEBHOOK_SECRET=${STRIPE_WEBHOOK_SECRET}
FRONTEND_URL=https://${SERVER_NAME}
ENV
    echo "  .env créé (mot de passe PostgreSQL généré)."
fi
chmod 600 "$ENV_FILE"

etape "4/7" "Certificat HTTPS et reverse proxy Nginx"
if [[ ! -f "$SSL_DIR/site.crt" ]]; then
    mkdir -p "$SSL_DIR"
    if [[ "$SERVER_NAME" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then SAN="IP:${SERVER_NAME}"; else SAN="DNS:${SERVER_NAME}"; fi
    openssl req -x509 -newkey rsa:2048 -nodes -days 365 \
        -keyout "$SSL_DIR/site.key" -out "$SSL_DIR/site.crt" \
        -subj "/CN=${SERVER_NAME}" -addext "subjectAltName=${SAN}" 2>/dev/null
    chmod 600 "$SSL_DIR/site.key"
    echo "  Certificat auto-signé créé : ${SSL_DIR}/site.crt"
else
    echo "  Certificat existant conservé."
fi
sed "s|__SERVER_NAME__|${SERVER_NAME}|g; s|__SSL_DIR__|${SSL_DIR}|g" \
    "$APP_DIR/deploy/nginx/upcycleconnect.conf" > /etc/nginx/sites-available/upcycleconnect
ln -sfn /etc/nginx/sites-available/upcycleconnect /etc/nginx/sites-enabled/upcycleconnect
rm -f /etc/nginx/sites-enabled/default
nginx -t
systemctl enable --now nginx >/dev/null
systemctl reload nginx
if command -v ufw >/dev/null && [[ "$(ufw status)" == *"Status: active"* ]]; then
    ufw allow 80/tcp >/dev/null && ufw allow 443/tcp >/dev/null
    echo "  Pare-feu ufw : ports 80 et 443 ouverts."
fi

etape "5/7" "Construction et démarrage des conteneurs"
cd "$APP_DIR"
docker compose up -d --build
echo -n "  Attente de l'API"
for i in $(seq 1 60); do
    curl -fsS http://127.0.0.1:8081/api/sante >/dev/null 2>&1 && break
    [[ $i -eq 60 ]] && { echo; fail "L'API ne répond pas : docker compose logs api postgres"; }
    echo -n "."; sleep 3
done
echo " OK"

etape "6/7" "Base de données (mode : ${MODE_BASE})"
if [[ "$MODE_BASE" == "vide" ]]; then
    existe="$(docker compose exec -T postgres sh -c \
        "psql -U \"\$POSTGRES_USER\" -d postgres -tAc \"SELECT 1 FROM pg_database WHERE datname='${BASE_VIDE_NOM}'\"" </dev/null)"
    if [[ -n "$existe" ]]; then
        echo "  Base ${BASE_VIDE_NOM} déjà créée."
    else
        sh db/creer_base_vide.sh "$BASE_VIDE_NOM"
    fi
    sed -i "s|^DB_NAME=.*|DB_NAME=${BASE_VIDE_NOM}|" "$ENV_FILE"
    docker compose up -d
else
    echo "  La base de démonstration est créée au premier démarrage (migrations + données de test)."
fi
docker compose exec -T postgres sh /db/migrer.sh </dev/null

etape "7/7" "Vérifications"
ok=1
curl -fsS http://127.0.0.1:8081/api/sante >/dev/null && echo "  API directe ............ OK" || { echo "  API directe ............ ECHEC"; ok=0; }
code_front="$(curl -ks -o /dev/null -w '%{http_code}' --resolve "${SERVER_NAME}:443:127.0.0.1" "https://${SERVER_NAME}/")"
[[ "$code_front" =~ ^(200|301|302)$ ]] && echo "  Front via Nginx (HTTPS)  OK (${code_front})" || { echo "  Front via Nginx (HTTPS)  ECHEC (${code_front})"; ok=0; }
curl -ksf --resolve "${SERVER_NAME}:443:127.0.0.1" "https://${SERVER_NAME}/api/sante" >/dev/null && echo "  API via Nginx (HTTPS) .. OK" || { echo "  API via Nginx (HTTPS) .. ECHEC"; ok=0; }
docker compose ps

echo
if [[ $ok -eq 1 ]]; then
    echo -e "\033[1;32mInstallation terminée.\033[0m Site : https://${SERVER_NAME}/"
else
    echo -e "\033[1;33mInstallation terminée avec des erreurs : voir ci-dessus et « docker compose logs ».\033[0m"
fi
cat <<SUITE

À faire à la main :
  - Stripe : lancer sur ce serveur « stripe listen --forward-to localhost:8081/api/stripe/webhook »,
    copier le secret whsec_... dans ${ENV_FILE} (STRIPE_WEBHOOK_SECRET), puis « docker compose up -d api ».
  - OneSignal : déclarer https://${SERVER_NAME} comme Site URL dans le tableau de bord.
  - Navigateurs : importer ${SSL_DIR}/site.crt dans les autorités de confiance des postes de test
    (sinon avertissement HTTPS et notifications push bloquées).
  - Pages et bibliothèques du front chargées depuis Internet (Vue, Chart.js, polices) : les postes
    doivent avoir accès à Internet.
  - Mise à jour ultérieure : git pull, puis relancer ce script.
SUITE

