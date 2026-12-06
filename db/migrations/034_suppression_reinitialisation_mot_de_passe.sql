-- Suppression de la réinitialisation du mot de passe par un administrateur.
--
-- La colonne doit_changer_mot_de_passe (migration 017) obligeait l'utilisateur à choisir un nouveau
-- mot de passe après une réinitialisation. Cette fonctionnalité est retirée de l'application :
-- la colonne ne sert plus. Les index de recherche de la migration 017 sont conservés.
ALTER TABLE utilisateurs DROP COLUMN IF EXISTS doit_changer_mot_de_passe;
