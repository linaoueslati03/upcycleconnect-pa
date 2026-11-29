-- Migration 014 : sessions stockées par empreinte.
-- La base ne garde plus le jeton lui-même mais son empreinte SHA-256 (voir empreinteJeton dans auth.go) :
-- une fuite de la table ne permet pas de se connecter. Les sessions existantes, stockées en clair,
-- sont supprimées (tout le monde doit se reconnecter).
DELETE FROM sessions;

ALTER TABLE sessions RENAME COLUMN token TO empreinte_token;
