-- Migration 015 : statuts de modération du forum.
-- Rend les statuts obligatoires et limite leurs valeurs.
--
-- Sujet : en attente de validation, validé ou rejeté.
ALTER TABLE forum_sujets
    ALTER COLUMN statut SET NOT NULL,
    ADD CONSTRAINT forum_sujets_statut_valide CHECK (statut IN ('en_attente', 'valide', 'rejete'));

-- Message : visible ou masqué par la modération.
ALTER TABLE forum_messages
    ALTER COLUMN statut SET NOT NULL,
    ADD CONSTRAINT forum_messages_statut_valide CHECK (statut IN ('visible', 'masque'));

-- Signalement : à traiter, traité ou rejeté.
ALTER TABLE forum_signalements
    ALTER COLUMN statut SET NOT NULL,
    ADD CONSTRAINT forum_signalements_statut_valide CHECK (statut IN ('a_traiter', 'traite', 'rejete'));
