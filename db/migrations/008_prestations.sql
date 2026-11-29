-- Migration 008 : catalogue des prestations.
-- Première version : catégorie en texte libre et statut avec majuscule, normalisés par les migrations 009 et 016.
CREATE TABLE prestations (
    id SERIAL PRIMARY KEY,
    titre VARCHAR(255) NOT NULL,
    categorie VARCHAR(100) NOT NULL,
    tarif DECIMAL(10, 2) NOT NULL,
    statut VARCHAR(50) DEFAULT 'Brouillon'
);
