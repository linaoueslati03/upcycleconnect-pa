-- Migration 003 : salariés de l'association.
-- Complète un compte utilisateur de rôle salarié (même identifiant) ;
-- est_responsable distingue les salariés qui peuvent valider le travail des autres.
CREATE TABLE salaries (
    utilisateur_id INT PRIMARY KEY REFERENCES utilisateurs(id) ON DELETE CASCADE,
    est_responsable BOOLEAN DEFAULT FALSE,
    created_at TIMESTAMP DEFAULT now()
);
