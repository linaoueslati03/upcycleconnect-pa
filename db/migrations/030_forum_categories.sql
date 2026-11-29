-- Migration 030 : catégories du forum.
--
-- Forum « classique » : catégories, nombre de vues et sujets épinglés.
-- Les noms et descriptions des catégories sont dans les fichiers de langue (forums.categories.<code>),
-- pour être traduits comme le reste du site.
CREATE TABLE forum_categories (
    id SERIAL PRIMARY KEY,
    code VARCHAR(30) NOT NULL UNIQUE,
    ordre INT NOT NULL
);

-- Référentiel des catégories du forum, dans l'ordre d'affichage.
INSERT INTO forum_categories (code, ordre) VALUES
    ('entraide', 1),
    ('bois', 2),
    ('textile', 3),
    ('metal_verre_plastique', 4),
    ('recup', 5),
    ('projets', 6),
    ('communaute', 7);

-- Les sujets déjà écrits vont dans « Vie de la communauté »
ALTER TABLE forum_sujets ADD COLUMN categorie_id INT REFERENCES forum_categories(id);
UPDATE forum_sujets SET categorie_id = (SELECT id FROM forum_categories WHERE code = 'communaute');
ALTER TABLE forum_sujets ALTER COLUMN categorie_id SET NOT NULL;

-- Compteur de vues et épinglage d'un sujet en tête de sa catégorie.
ALTER TABLE forum_sujets
    ADD COLUMN nb_vues INT NOT NULL DEFAULT 0,
    ADD COLUMN epingle BOOLEAN NOT NULL DEFAULT false;

-- Liste des sujets d'une catégorie, et nombre de messages visibles par auteur.
CREATE INDEX forum_sujets_categorie ON forum_sujets (categorie_id, statut);
CREATE INDEX forum_messages_auteur ON forum_messages (auteur_utilisateur_id) WHERE statut = 'visible';
