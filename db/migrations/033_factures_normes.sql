-- Factures conformes aux mentions obligatoires (service-public.gouv.fr, fiches F31808, F23208 et F23211) :
-- identité de l'entreprise qui facture, numérotation chronologique et continue, montants HT / TVA / TTC.

-- Identité d'UpcycleConnect imprimée sur chaque facture (une seule ligne, id = 1).
-- UpcycleConnect est l'entreprise fictive du sujet : le SIREN et le numéro de TVA sont des valeurs
-- d'exemple (le SIREN 123 456 789 ne respecte pas la clé de contrôle d'un vrai SIREN), à remplacer
-- par les vraies valeurs dans une utilisation réelle.
CREATE TABLE informations_entreprise (
    id INT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    denomination VARCHAR(150) NOT NULL,
    forme_juridique VARCHAR(50) NOT NULL,
    capital NUMERIC(12, 2) NOT NULL CHECK (capital >= 0),
    adresse VARCHAR(255) NOT NULL,
    siren CHAR(9) NOT NULL CHECK (siren ~ '^[0-9]{9}$'),
    tva_intracommunautaire VARCHAR(20) NOT NULL,
    taux_tva NUMERIC(4, 2) NOT NULL DEFAULT 20 CHECK (taux_tva >= 0 AND taux_tva < 100)
);

-- Adresse du siège : celle des bureaux administratifs donnée par le sujet.
INSERT INTO informations_entreprise (denomination, forme_juridique, capital, adresse, siren, tva_intracommunautaire)
VALUES ('UpcycleConnect', 'SAS', 10000, '174, rue La Fayette, 75010 Paris', '123456789', 'FR32123456789');

-- Numéros des factures. Le numéro est attribué dans la même transaction que l'enregistrement du PDF :
-- si la création échoue, le numéro n'est pas consommé, la suite reste donc continue (sans trou).
-- La numérotation repart à 1 chaque année (séries par année, admises par F23208) : FAC-2026-000001.
CREATE TABLE factures (
    id SERIAL PRIMARY KEY,
    numero VARCHAR(20) NOT NULL UNIQUE,
    annee INT NOT NULL,
    rang INT NOT NULL CHECK (rang > 0),
    commande_id INT NOT NULL REFERENCES commandes(id),
    document_id INT NOT NULL UNIQUE REFERENCES documents(id),
    destinataire_id INT NOT NULL REFERENCES utilisateurs(id),
    montant_ht NUMERIC(10, 2) NOT NULL,
    montant_tva NUMERIC(10, 2) NOT NULL,
    montant_ttc NUMERIC(10, 2) NOT NULL,
    date_emission TIMESTAMP NOT NULL DEFAULT now(),
    UNIQUE (annee, rang)
);

-- Facture de la commission prélevée par UpcycleConnect, adressée au vendeur d'un objet : nouveau type
-- de document, distinct de la facture de l'acheteur (type « facture »).
ALTER TABLE documents DROP CONSTRAINT documents_type_valide;
ALTER TABLE documents ADD CONSTRAINT documents_type_valide CHECK (
    type_document IN (
        'fiche_atelier',
        'fiche_evenement',
        'fiche_formation',
        'attestation_inscription',
        'contrat',
        'document_administratif',
        'bon_depot',
        'facture',
        'facture_commission'
    )
);
