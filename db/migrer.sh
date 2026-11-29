#!/bin/sh
# Applique les migrations SQL qui ne l'ont pas encore été, dans l'ordre de leur nom de fichier.
# Lancé dans le conteneur postgres (par initialiser.sh, creer_base_vide.sh ou à la main après un git pull) :
#   docker compose exec postgres sh /db/migrer.sh
# Utilise les variables POSTGRES_USER et POSTGRES_DB du conteneur.

set -e

# Masque les messages NOTICE de PostgreSQL (par exemple « existe déjà »).
export PGOPTIONS="--client-min-messages=warning"

PSQL="psql -v ON_ERROR_STOP=1 --username $POSTGRES_USER --dbname $POSTGRES_DB --quiet"

# Table qui retient le nom de chaque migration déjà appliquée.
$PSQL -c "CREATE TABLE IF NOT EXISTS schema_migrations (
    version VARCHAR(255) PRIMARY KEY,
    date_application TIMESTAMP DEFAULT now()
);"

# Chaque migration non appliquée est exécutée dans une seule transaction avec son enregistrement
# dans schema_migrations : en cas d'erreur, rien n'est appliqué et elle sera retentée au prochain lancement.
for fichier in /db/migrations/*.sql; do
    version=$(basename "$fichier")
    deja_appliquee=$($PSQL --tuples-only --no-align \
        -c "SELECT 1 FROM schema_migrations WHERE version = '$version'")

    if [ -z "$deja_appliquee" ]; then
        echo "Migration $version"
        $PSQL --single-transaction \
            -f "$fichier" \
            -c "INSERT INTO schema_migrations (version) VALUES ('$version')"
    fi
done
