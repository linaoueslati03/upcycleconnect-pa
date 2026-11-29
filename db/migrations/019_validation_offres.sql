-- Migration 019 : circuit de validation des offres.
-- Un salarié soumet son offre (en_attente), un responsable la publie ou la refuse avec un motif.
--
-- Renseigne les statuts manquants avant de les rendre obligatoires.
UPDATE evenements SET statut = 'brouillon' WHERE statut IS NULL;
UPDATE ateliers SET statut = 'brouillon' WHERE statut IS NULL;
UPDATE formations SET statut = 'brouillon' WHERE statut IS NULL;

-- Même cycle de vie et même motif de refus pour les événements, les ateliers et les formations.
ALTER TABLE evenements
    ALTER COLUMN statut SET NOT NULL,
    ADD COLUMN motif_refus TEXT,
    ADD CONSTRAINT evenements_statut_valide
        CHECK (statut IN ('brouillon', 'en_attente', 'publie', 'refuse', 'annule', 'termine'));

ALTER TABLE ateliers
    ALTER COLUMN statut SET NOT NULL,
    ADD COLUMN motif_refus TEXT,
    ADD CONSTRAINT ateliers_statut_valide
        CHECK (statut IN ('brouillon', 'en_attente', 'publie', 'refuse', 'annule', 'termine'));

ALTER TABLE formations
    ALTER COLUMN statut SET NOT NULL,
    ADD COLUMN motif_refus TEXT,
    ADD CONSTRAINT formations_statut_valide
        CHECK (statut IN ('brouillon', 'en_attente', 'publie', 'refuse', 'annule', 'termine'));
