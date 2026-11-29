-- Migration 018 : gestion des conteneurs.
--
-- Recalcule le statut des conteneurs à partir des dépôts déjà présents.
UPDATE conteneurs SET statut = 'vide' WHERE statut IS NULL;

UPDATE conteneurs c SET statut = 'occupe'
    WHERE EXISTS (SELECT 1 FROM depots d WHERE d.conteneur_id = c.id AND d.statut = 'deposee');

-- Statut obligatoire : vide, occupé ou en maintenance.
ALTER TABLE conteneurs
    ALTER COLUMN statut SET NOT NULL,
    ADD CONSTRAINT conteneurs_statut_valide CHECK (statut IN ('vide', 'occupe', 'maintenance'));

-- Un conteneur ne contient qu'un objet à la fois : un seul dépôt validé ou déposé par conteneur.
CREATE UNIQUE INDEX depots_un_objet_par_conteneur
    ON depots (conteneur_id)
    WHERE statut IN ('validee', 'deposee');

-- Historique des changements de statut d'un conteneur (qui, quand, pourquoi, pour quel dépôt).
CREATE TABLE historique_conteneurs (
    id SERIAL PRIMARY KEY,
    conteneur_id INT NOT NULL REFERENCES conteneurs(id),
    ancien_statut VARCHAR(20),
    nouveau_statut VARCHAR(20) NOT NULL,
    depot_id INT REFERENCES depots(id),
    auteur_id INT REFERENCES utilisateurs(id),
    motif TEXT,
    date_changement TIMESTAMP NOT NULL DEFAULT now()
);

-- Affichage de l'historique d'un conteneur, du plus récent au plus ancien.
CREATE INDEX historique_conteneurs_conteneur ON historique_conteneurs (conteneur_id, date_changement DESC);
