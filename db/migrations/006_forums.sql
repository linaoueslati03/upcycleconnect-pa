-- Migration 006 : forum communautaire et sa modération.
--
-- Sujet de discussion ; un nouveau sujet attend la validation d'un modérateur (en_attente).
CREATE TABLE forum_sujets (
    id SERIAL PRIMARY KEY,
    titre VARCHAR(150) NOT NULL,
    auteur_utilisateur_id INT NOT NULL REFERENCES utilisateurs(id),
    statut VARCHAR(20) DEFAULT 'en_attente',
    created_at TIMESTAMP DEFAULT now()
);

-- Messages postés dans un sujet, masquables par la modération (statut).
CREATE TABLE forum_messages (
    id SERIAL PRIMARY KEY,
    sujet_id INT NOT NULL REFERENCES forum_sujets(id) ON DELETE CASCADE,
    auteur_utilisateur_id INT NOT NULL REFERENCES utilisateurs(id),
    contenu TEXT NOT NULL,
    statut VARCHAR(20) DEFAULT 'visible',
    created_at TIMESTAMP DEFAULT now()
);

-- Signalements d'un message par un utilisateur, à traiter par la modération.
CREATE TABLE forum_signalements (
    id SERIAL PRIMARY KEY,
    message_id INT NOT NULL REFERENCES forum_messages(id) ON DELETE CASCADE,
    signale_par_utilisateur_id INT NOT NULL REFERENCES utilisateurs(id),
    motif TEXT,
    statut VARCHAR(20) DEFAULT 'a_traiter',
    created_at TIMESTAMP DEFAULT now()
);

-- Journal des actions de modération (cible_type et cible_id désignent le sujet ou le message concerné).
CREATE TABLE moderation_actions (
    id SERIAL PRIMARY KEY,
    salarie_id INT NOT NULL REFERENCES salaries(utilisateur_id),
    cible_type VARCHAR(20) NOT NULL,
    cible_id INT NOT NULL,
    action VARCHAR(30) NOT NULL,
    created_at TIMESTAMP DEFAULT now()
);
