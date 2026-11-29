-- Migration 029 : forum public.
--
-- Forum public : tout le monde peut lire les sujets publics, seuls les inscrits connectés peuvent écrire.
-- Chaque sujet est « public » (lisible aussi par les visiteurs) ou « membres » (réservé aux inscrits connectés),
-- au choix de son auteur.
-- Les sujets déjà écrits passent en « membres » : leurs auteurs les ont publiés quand le forum était fermé.
ALTER TABLE forum_sujets
    ADD COLUMN visibilite VARCHAR(10) NOT NULL DEFAULT 'membres'
        CONSTRAINT forum_sujets_visibilite_valide CHECK (visibilite IN ('public', 'membres'));

-- Les nouveaux sujets sont publics par défaut
ALTER TABLE forum_sujets ALTER COLUMN visibilite SET DEFAULT 'public';

-- Liste publique (sujets validés, du plus récent au plus ancien) et lecture des messages d'un sujet
CREATE INDEX forum_sujets_valides ON forum_sujets (visibilite, created_at DESC) WHERE statut = 'valide';
CREATE INDEX forum_messages_sujet ON forum_messages (sujet_id, created_at);
