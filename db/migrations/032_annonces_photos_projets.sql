-- Migration 032 : projets potentiels, photos des annonces et réservation des dons.
--
-- Annonces : projets potentiels, photos et réservation des dons.
--
-- Le sujet demande des « filtres de recherche avancés par type, localisation et projet potentiel ».
-- Un projet potentiel dit ce que l'objet pourrait devenir ; l'auteur en choisit 3 au plus dans une liste fixe
-- (les noms affichés sont dans les fichiers de langue : annonces.projets.<code>).
ALTER TABLE annonces
    ADD COLUMN projets_potentiels TEXT[] NOT NULL DEFAULT '{}'
        CONSTRAINT annonces_projets_potentiels_valides CHECK (
            projets_potentiels <@ ARRAY['meuble', 'luminaire', 'decoration', 'rangement', 'jardin', 'mode', 'jouets', 'bricolage']
            AND cardinality(projets_potentiels) <= 3
        );

-- Annonces déjà publiées : propositions déduites du matériau (l'auteur peut les changer)
UPDATE annonces a SET projets_potentiels = CASE c.code
        WHEN 'bois' THEN ARRAY['meuble', 'rangement']
        WHEN 'metal' THEN ARRAY['bricolage', 'luminaire']
        WHEN 'textile' THEN ARRAY['mode', 'decoration']
        WHEN 'verre' THEN ARRAY['luminaire', 'decoration']
        WHEN 'plastique' THEN ARRAY['jardin', 'jouets']
    END
FROM categories_materiaux c
WHERE c.id = a.categorie_id AND a.projets_potentiels = '{}';

-- Photos des annonces (4 au plus), stockées dans la base comme celles des projets
CREATE TABLE photos_annonce (
    id SERIAL PRIMARY KEY,
    annonce_id INT NOT NULL REFERENCES annonces(id) ON DELETE CASCADE,
    type_mime VARCHAR(20) NOT NULL CHECK (type_mime IN ('image/jpeg', 'image/png', 'image/webp')),
    contenu BYTEA NOT NULL,
    taille INT NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT now()
);

-- Affichage des photos d'une annonce et de la liste des annonces en ligne.
CREATE INDEX photos_annonce_annonce ON photos_annonce (annonce_id, id);
CREATE INDEX annonces_en_ligne ON annonces (date_creation DESC) WHERE statut = 'en_ligne';

-- Don réservé : statut « reservee » avec la personne qui le récupère dans acheteur_id.
-- (Une vente en cours de paiement est « reservee » sans acheteur_id, voir commandes.go.)
COMMENT ON COLUMN annonces.acheteur_id IS
    'Vente : acheteur, rempli au paiement. Don : personne qui l''a réservé (rempli dès la réservation).';
