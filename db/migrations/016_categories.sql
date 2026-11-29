-- Migration 016 : catégories administrables.
-- Les catégories de prestations et de matériaux deviennent des listes gérées par l'administrateur
-- (libellé et activation), au lieu de texte libre.
--
-- Catégories de prestations.
CREATE TABLE categories_prestations (
    id SERIAL PRIMARY KEY,
    libelle VARCHAR(100) UNIQUE NOT NULL,
    actif BOOLEAN NOT NULL DEFAULT TRUE
);

-- Reprend les catégories déjà saisies en texte libre dans les prestations.
INSERT INTO categories_prestations (libelle)
    SELECT DISTINCT categorie FROM prestations;

-- Relie chaque prestation à sa catégorie, puis supprime l'ancienne colonne texte.
ALTER TABLE prestations ADD COLUMN categorie_id INT REFERENCES categories_prestations(id);

UPDATE prestations p SET categorie_id = c.id
    FROM categories_prestations c
    WHERE c.libelle = p.categorie;

ALTER TABLE prestations
    ALTER COLUMN categorie_id SET NOT NULL,
    DROP COLUMN categorie;

-- Catégories de matériaux : ajout d'un libellé affichable (déduit du code) et d'un indicateur d'activation.
ALTER TABLE categories_materiaux
    ADD COLUMN libelle VARCHAR(100),
    ADD COLUMN actif BOOLEAN NOT NULL DEFAULT TRUE;

UPDATE categories_materiaux SET libelle = initcap(code);
UPDATE categories_materiaux SET libelle = 'Métal' WHERE code = 'metal';

ALTER TABLE categories_materiaux ALTER COLUMN libelle SET NOT NULL;
