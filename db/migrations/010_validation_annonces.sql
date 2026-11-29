-- Migration 010 : validation des annonces.
-- Une nouvelle annonce attend la validation d'un salarié (en_attente) avant d'être en ligne ;
-- la contrainte fixe le cycle de vie : en attente, refusée, en ligne, réservée, cédée.
ALTER TABLE annonces ALTER COLUMN statut SET DEFAULT 'en_attente';
ALTER TABLE annonces ADD CONSTRAINT annonces_statut_valide
    CHECK (statut IN ('en_attente', 'refusee', 'en_ligne', 'reservee', 'cedee'));
