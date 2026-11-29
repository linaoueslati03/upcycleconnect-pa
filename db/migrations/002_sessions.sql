-- Migration 002 : sessions de connexion.
-- Une ligne par jeton de connexion délivré à la connexion, avec sa date d'expiration.
-- Les sessions sont supprimées avec l'utilisateur (ON DELETE CASCADE).
CREATE TABLE sessions (
    token VARCHAR(64) PRIMARY KEY,
    utilisateur_id INT NOT NULL REFERENCES utilisateurs(id) ON DELETE CASCADE,
    date_creation TIMESTAMP DEFAULT now(),
    date_expiration TIMESTAMP NOT NULL
);
