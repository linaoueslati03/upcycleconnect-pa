-- Migration 031 : projets d'upcycling avec photos.
--
-- Projets d'upcycling (sujet : « documenter les étapes de transformation des objets et partager leurs créations
-- avec la communauté » ; professionnels : « mise en avant des projets »).
-- Un projet a un matériau principal et un compteur de vues ; chaque étape a un titre, un moment (avant, pendant,
-- après) et jusqu'à 3 photos, stockées dans la base comme les PDF (rien à configurer au déploiement, et les
-- sauvegardes de la base les contiennent). La mise en avant est une campagne publicitaire active qui cible le projet.
ALTER TABLE projets_upcycling
    ADD COLUMN materiau_id INT REFERENCES categories_materiaux(id) ON DELETE SET NULL,
    ADD COLUMN nb_vues INT NOT NULL DEFAULT 0;

-- Titre et moment de l'étape (avant, pendant ou après la transformation).
ALTER TABLE etapes_projet
    ADD COLUMN titre VARCHAR(120) NOT NULL DEFAULT '',
    ADD COLUMN moment VARCHAR(10) NOT NULL DEFAULT 'pendant'
        CONSTRAINT etapes_projet_moment_valide CHECK (moment IN ('avant', 'pendant', 'apres'));

-- Photos d'une étape (JPEG, PNG ou WebP), supprimées avec l'étape.
CREATE TABLE photos_projet (
    id SERIAL PRIMARY KEY,
    etape_id INT NOT NULL REFERENCES etapes_projet(id) ON DELETE CASCADE,
    type_mime VARCHAR(20) NOT NULL CHECK (type_mime IN ('image/jpeg', 'image/png', 'image/webp')),
    contenu BYTEA NOT NULL,
    taille INT NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT now()
);

-- Affichage des photos d'une étape, des étapes d'un projet, et de la galerie des projets partagés.
CREATE INDEX photos_projet_etape ON photos_projet (etape_id, id);
CREATE INDEX etapes_projet_projet ON etapes_projet (projet_id, ordre);
CREATE INDEX projets_upcycling_partages ON projets_upcycling (date_creation DESC) WHERE partage_public;
