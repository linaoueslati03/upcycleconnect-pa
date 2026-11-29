-- Migration 017 : recherche d'utilisateurs et réinitialisation du mot de passe.
--
-- Mis à vrai quand un administrateur réinitialise le mot de passe : l'utilisateur devra le changer à la connexion.
ALTER TABLE utilisateurs ADD COLUMN doit_changer_mot_de_passe BOOLEAN NOT NULL DEFAULT FALSE;

-- Extension trigrammes, nécessaire à l'index de recherche approximative ci-dessous.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- Recherche par morceau de nom, prénom ou e-mail (LIKE '%...%') sans parcourir toute la table.
CREATE INDEX utilisateurs_recherche_index ON utilisateurs
    USING gin ((lower(nom || ' ' || prenom || ' ' || email)) gin_trgm_ops);

-- Filtre de la liste des utilisateurs par rôle et statut.
CREATE INDEX utilisateurs_role_statut_index ON utilisateurs (role_id, statut);
