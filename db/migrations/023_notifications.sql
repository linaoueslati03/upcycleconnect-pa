-- Migration 023 : historique des notifications push (OneSignal) envoyées par l'administration.
-- Le titre et le message sont stockés en français et en anglais.
-- cible = 'prediction' vise les acteurs dont la prochaine demande prédite est classe_predite :
-- la dernière contrainte impose classe_predite pour cette cible et l'interdit pour les autres.
CREATE TABLE notifications (
    id SERIAL PRIMARY KEY,
    titre_fr VARCHAR(100) NOT NULL,
    message_fr VARCHAR(500) NOT NULL,
    titre_en VARCHAR(100) NOT NULL,
    message_en VARCHAR(500) NOT NULL,
    cible VARCHAR(20) NOT NULL
        CHECK (cible IN ('tous', 'particuliers', 'professionnels', 'utilisateur', 'prediction')),
    destinataire_id INT REFERENCES utilisateurs(id) ON DELETE SET NULL,
    classe_predite VARCHAR(20),
    nb_destinataires INT NOT NULL DEFAULT 0 CHECK (nb_destinataires >= 0),
    statut VARCHAR(10) NOT NULL CHECK (statut IN ('envoyee', 'echec')),
    erreur TEXT,
    onesignal_id VARCHAR(100),
    auteur_id INT REFERENCES utilisateurs(id) ON DELETE SET NULL,
    date_envoi TIMESTAMP NOT NULL DEFAULT now(),
    CHECK ((cible = 'prediction') = (classe_predite IS NOT NULL))
);

-- Liste des notifications, de la plus récente à la plus ancienne.
CREATE INDEX notifications_date ON notifications (date_envoi DESC);
