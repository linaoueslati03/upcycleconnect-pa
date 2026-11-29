#!/bin/sh
# Initialise la base de développement : migrations puis données de démonstration (db/seeds).
# Exécuté automatiquement par l'image postgres (monté dans /docker-entrypoint-initdb.d),
# uniquement à la première création du volume de données.

set -e

sh /db/migrer.sh

for fichier in /db/seeds/*.sql; do
    echo "Données $(basename "$fichier")"
    psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" --quiet -f "$fichier"
done
