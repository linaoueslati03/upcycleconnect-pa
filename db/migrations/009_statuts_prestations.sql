-- Migration 009 : normalisation du statut des prestations.
-- Les anciens libellés ('Publiée', 'Brouillon') deviennent des codes ('publie', 'brouillon'),
-- puis une contrainte interdit toute autre valeur.
UPDATE prestations SET statut = 'publie' WHERE statut = 'Publiée';
UPDATE prestations SET statut = 'brouillon' WHERE statut <> 'publie';

-- Nouvelle valeur par défaut et contrainte sur les deux seuls statuts admis.
ALTER TABLE prestations ALTER COLUMN statut SET DEFAULT 'brouillon';
ALTER TABLE prestations ADD CONSTRAINT prestations_statut_valide CHECK (statut IN ('brouillon', 'publie'));
