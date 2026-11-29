-- Migration 001 : comptes utilisateurs.
-- Crée le référentiel des rôles et des langues, puis la table des utilisateurs qui s'y rattache.
-- Base de l'authentification et des droits de toute l'application.
--
-- Rôles possibles : le code sert dans l'API pour contrôler les droits, le libellé sert à l'affichage.
CREATE TABLE roles (
    id SERIAL PRIMARY KEY,
    code VARCHAR(20) UNIQUE NOT NULL,
    libelle VARCHAR(50) NOT NULL
);

-- Référentiel des quatre rôles de la plateforme.
INSERT INTO roles (code, libelle) VALUES
    ('particulier', 'Particulier'),
    ('professionnel', 'Professionnel'),
    ('salarie', 'Salarié'),
    ('administrateur', 'Administrateur');

-- Langues proposées dans l'interface (choix de la langue préférée).
CREATE TABLE langues (
    id SERIAL PRIMARY KEY,
    code VARCHAR(5) UNIQUE NOT NULL,
    libelle VARCHAR(50) NOT NULL,
    actif BOOLEAN DEFAULT TRUE
);

-- Référentiel des langues disponibles au lancement : français et anglais.
INSERT INTO langues (code, libelle) VALUES
    ('fr', 'Français'),
    ('en', 'English');

-- Compte d'un utilisateur, quel que soit son rôle. Le mot de passe n'est jamais stocké en clair,
-- seulement son empreinte (hash). upcycling_score et tutoriel_vu servent à l'espace particulier.
CREATE TABLE utilisateurs (
    id SERIAL PRIMARY KEY,
    role_id INT NOT NULL REFERENCES roles(id),
    nom VARCHAR(100) NOT NULL,
    prenom VARCHAR(100) NOT NULL,
    email VARCHAR(150) UNIQUE NOT NULL,
    mot_de_passe_hash VARCHAR(255) NOT NULL,
    statut VARCHAR(20) DEFAULT 'actif',
    langue_preferee_id INT REFERENCES langues(id),
    upcycling_score INT DEFAULT 0,
    tutoriel_vu BOOLEAN DEFAULT FALSE,
    date_tutoriel_vu TIMESTAMP,
    date_creation TIMESTAMP DEFAULT now()
);
