"""Paramètres de connexion à PostgreSQL pour les scripts du bloc Sciences.

Les valeurs viennent, par ordre de priorité, des variables d'environnement, du fichier .env
à la racine du projet (le même que celui de docker compose), puis de valeurs par défaut
adaptées au conteneur postgres lancé en local (port 5433).
"""

import os
from pathlib import Path

# Racine du dépôt (dossier parent de sciences/), où se trouve le fichier .env.
RACINE = Path(__file__).resolve().parent.parent


def lire_env():
    """Lit le fichier .env de la racine du projet.

    Les lignes vides, les commentaires et les lignes sans « = » sont ignorés ;
    les guillemets autour d'une valeur sont retirés.

    Returns:
        dict: les couples clé-valeur lus (vide si le fichier n'existe pas).
    """
    valeurs = {}
    fichier = RACINE / ".env"
    if fichier.exists():
        for ligne in fichier.read_text(encoding="utf-8").splitlines():
            ligne = ligne.strip()
            if not ligne or ligne.startswith("#") or "=" not in ligne:
                continue
            cle, valeur = ligne.split("=", 1)
            valeurs[cle.strip()] = valeur.strip().strip('"').strip("'")
    return valeurs


def parametres_connexion():
    """Construit les paramètres de connexion attendus par psycopg.connect.

    Returns:
        dict: host, port, user, password et dbname.
    """
    env = lire_env()

    def variable(nom, defaut):
        """Renvoie la valeur de la variable d'environnement, sinon celle du .env, sinon le défaut."""
        return os.environ.get(nom) or env.get(nom) or defaut

    return {
        "host": variable("DB_HOST", "localhost"),
        "port": variable("DB_PORT", "5433"),
        "user": variable("DB_USER", "postgres"),
        "password": variable("DB_PASSWORD", "postgres"),
        "dbname": variable("DB_NAME", "upcycleconnect"),
    }
