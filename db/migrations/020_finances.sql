-- Migration 020 : finances (commission, Premium, publicité, paiements, charges).
-- La table paiements est le point d'entrée unique de toutes les recettes (enregistrerPaiement côté API),
-- le reporting financier en est déduit.
--
-- Paramètres financiers : une seule ligne possible (id = 1). Les bornes de la commission (5 à 10 %)
-- et du prix Premium (15 à 30 euros par mois) sont celles du sujet.
CREATE TABLE parametres_finances (
    id INT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    taux_commission NUMERIC(4, 2) NOT NULL DEFAULT 8.00
        CHECK (taux_commission BETWEEN 5 AND 10),
    prix_premium_mensuel NUMERIC(8, 2) NOT NULL DEFAULT 20.00
        CHECK (prix_premium_mensuel BETWEEN 15 AND 30),
    date_modification TIMESTAMP NOT NULL DEFAULT now()
);

-- Ligne unique de paramètres, avec les valeurs par défaut.
INSERT INTO parametres_finances (id) VALUES (1);

-- Historique des abonnements Premium (un abonnement Stripe au plus par ligne).
CREATE TABLE abonnements (
    id SERIAL PRIMARY KEY,
    utilisateur_id INT NOT NULL REFERENCES utilisateurs(id),
    montant_mensuel NUMERIC(8, 2) NOT NULL CHECK (montant_mensuel > 0),
    statut VARCHAR(20) NOT NULL DEFAULT 'actif'
        CHECK (statut IN ('actif', 'resilie', 'expire')),
    stripe_abonnement_id VARCHAR(100) UNIQUE,
    date_debut DATE NOT NULL DEFAULT CURRENT_DATE,
    date_fin DATE,
    CHECK (date_fin IS NULL OR date_fin >= date_debut)
);

-- Un seul abonnement actif à la fois par utilisateur.
CREATE UNIQUE INDEX abonnements_un_actif_par_utilisateur
    ON abonnements (utilisateur_id)
    WHERE statut = 'actif';

-- Reprise des comptes déjà premium : un abonnement actif au prix courant.
INSERT INTO abonnements (utilisateur_id, montant_mensuel)
    SELECT u.id, p.prix_premium_mensuel
    FROM utilisateurs u, parametres_finances p
    WHERE u.abonnement = 'premium';

-- Campagnes publicitaires payées par un utilisateur pour mettre en avant un projet ou une annonce
-- (100 à 500 euros par mois).
CREATE TABLE campagnes_publicitaires (
    id SERIAL PRIMARY KEY,
    utilisateur_id INT NOT NULL REFERENCES utilisateurs(id),
    cible_type VARCHAR(20) NOT NULL CHECK (cible_type IN ('projet', 'annonce')),
    cible_id INT NOT NULL,
    montant_mensuel NUMERIC(8, 2) NOT NULL CHECK (montant_mensuel BETWEEN 100 AND 500),
    statut VARCHAR(20) NOT NULL DEFAULT 'active'
        CHECK (statut IN ('active', 'terminee', 'annulee')),
    date_debut DATE NOT NULL,
    date_fin DATE,
    CHECK (date_fin IS NULL OR date_fin >= date_debut)
);

-- Toutes les recettes de la plateforme. La dernière contrainte impose une commission
-- si et seulement si le paiement est une vente entre utilisateurs.
CREATE TABLE paiements (
    id SERIAL PRIMARY KEY,
    utilisateur_id INT NOT NULL REFERENCES utilisateurs(id),
    source VARCHAR(20) NOT NULL
        CHECK (source IN ('abonnement', 'vente', 'publicite', 'formation', 'atelier', 'evenement')),
    reference_id INT,
    montant NUMERIC(10, 2) NOT NULL CHECK (montant > 0),
    taux_commission NUMERIC(4, 2) CHECK (taux_commission BETWEEN 5 AND 10),
    montant_commission NUMERIC(10, 2) CHECK (montant_commission >= 0),
    statut VARCHAR(20) NOT NULL DEFAULT 'reussi'
        CHECK (statut IN ('en_attente', 'reussi', 'echoue', 'rembourse')),
    stripe_id VARCHAR(100) UNIQUE,
    date_paiement TIMESTAMP NOT NULL DEFAULT now(),
    CHECK ((source = 'vente') = (taux_commission IS NOT NULL AND montant_commission IS NOT NULL))
);

-- Index du reporting : par date, par source et par utilisateur.
CREATE INDEX paiements_date ON paiements (date_paiement DESC);
CREATE INDEX paiements_source_date ON paiements (source, date_paiement DESC);
CREATE INDEX paiements_utilisateur ON paiements (utilisateur_id, date_paiement DESC);

-- Reprise des inscriptions payantes déjà enregistrées comme paiements.
INSERT INTO paiements (utilisateur_id, source, reference_id, montant, date_paiement)
    SELECT utilisateur_id, type_offre, offre_id, montant_paye, date_inscription
    FROM inscriptions
    WHERE montant_paye > 0 AND type_offre IN ('formation', 'atelier', 'evenement');

-- Charges de l'association (salaires, loyers…), pour le calcul du résultat dans le reporting.
CREATE TABLE charges (
    id SERIAL PRIMARY KEY,
    libelle VARCHAR(150) NOT NULL,
    categorie VARCHAR(30) NOT NULL
        CHECK (categorie IN ('salaires', 'loyers', 'infrastructure', 'marketing', 'autre')),
    montant NUMERIC(10, 2) NOT NULL CHECK (montant > 0),
    date_charge DATE NOT NULL,
    auteur_id INT REFERENCES utilisateurs(id),
    date_creation TIMESTAMP NOT NULL DEFAULT now()
);

CREATE INDEX charges_date ON charges (date_charge DESC);
