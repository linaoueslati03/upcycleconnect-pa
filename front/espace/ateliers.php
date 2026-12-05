<?php
/**
 * Ateliers animés par le salarié connecté.
 *
 * Liste filtrée par statut (un clic sur un atelier ouvre sa fiche de détail), création et modification d'un atelier (enregistré en brouillon ou soumis à
 * validation), suppression. Un atelier en attente est publié par un administrateur (page admin Validations) :
 * le salarié ne peut pas le valider lui-même. L'adresse ateliers?modifier=12 (lien du planning) ouvre
 * directement le formulaire de modification.
 *
 * Rôles autorisés : salarié.
 * Le contrôle du rôle dans le navigateur vient de espace/inclus/espace.php ; l'API vérifie aussi le rôle.
 * Données : GET et POST /api/ateliers, PUT et DELETE /api/ateliers/{id}.
 *
 * @see js/ateliers.js
 */
require "inclus/espace.php";
$titrePage = "salaries.ateliers.titre";
?>
<!DOCTYPE html>
<html lang="fr">

<head>
    <?php include "../inclus/entete.php"; ?>
</head>

<body>
    <?php include "../inclus/navigation.php"; ?>

    <div id="app">
        <main>

            <div class="page-header">
                <h1>{{ $t('salaries.ateliers.titre') }}</h1>
                <button class="btn-primary" @click="ouvrirCreation">+ {{ $t('salaries.ateliers.creer') }}</button>
            </div>

            <!-- Filtre par statut -->
            <div class="filtres">
                <button v-for="filtre in filtres" :key="filtre.valeur"
                    class="pill" :class="{ active: statutSelectionne === filtre.valeur }"
                    @click="statutSelectionne = filtre.valeur">
                    {{ $t(filtre.nom) }}
                </button>
            </div>

            <p v-if="erreur" class="erreur">{{ erreur }}</p>
            <p v-if="confirmation" class="succes">{{ $t('salaries.ateliers.enregistre') }}</p>

            <!-- Liste des ateliers -->
            <div class="ateliers">
                <div v-for="atelier in ateliersFiltres" :key="atelier.id" class="atelier-row">
                    <!-- Un clic sur l'atelier ouvre sa fiche de détail -->
                    <button type="button" class="ouvrir-fiche" @click="ficheOuverte = { ...atelier, type: 'atelier' }">
                        <span class="atelier-titre">{{ atelier.titre }}</span>
                        <span class="atelier-date">{{ formaterDate(atelier.date_debut) }}</span>
                    </button>
                    <span class="badge-statut" :class="'statut-' + atelier.statut">
                        {{ formaterStatut(atelier.statut) }}
                    </span>
                    <button class="btn-modifier" @click="modifierAtelier(atelier.id)">{{ $t('commun.modifier') }}</button>
                    <button class="btn-modifier" @click="supprimer(atelier.id)">{{ $t('commun.supprimer') }}</button>
                </div>
            </div>

            <!-- Fenêtre de détail de l'atelier cliqué (composant commun assets/js/fiche-offre.js) -->
            <fiche-offre :offre="ficheOuverte" @fermer="ficheOuverte = null">
                <button v-if="ficheOuverte" type="button" class="btn-primary" @click="modifierAtelier(ficheOuverte.id); ficheOuverte = null">{{ $t('commun.modifier') }}</button>
            </fiche-offre>

            <!-- Fenêtre modale : créer ou modifier un atelier -->
            <fenetre-modale :ouverte="formulaireOuvert" :titre="editionId ? $t('salaries.ateliers.modifier') : $t('salaries.ateliers.creer')" @fermer="formulaireOuvert = false">
                <form @submit.prevent>

                <div class="form-group">
                    <label for="titre-offre">{{ $t('commun.titre') }}</label>
                    <input type="text" id="titre-offre" v-model="formulaire.titre" required>
                </div>

                <div class="form-group">
                    <label for="description">{{ $t('commun.description') }}</label>
                    <textarea id="description" v-model="formulaire.description"></textarea>
                </div>

                <div class="form-group">
                    <label for="date-debut">{{ $t('commun.date_debut') }}</label>
                    <input type="datetime-local" id="date-debut" v-model="formulaire.date_debut" required>
                </div>

                <div class="form-group">
                    <label for="date-fin">{{ $t('commun.date_fin') }}</label>
                    <input type="datetime-local" id="date-fin" v-model="formulaire.date_fin">
                </div>

                <div class="form-group">
                    <label for="lieu">{{ $t('commun.lieu') }}</label>
                    <input type="text" id="lieu" v-model="formulaire.lieu">
                </div>

                <p v-if="erreurFormulaire" class="erreur">{{ erreurFormulaire }}</p>

                <div class="form-buttons">
                    <button type="button" class="button-draft" @click="envoyerAtelier('brouillon')">
                        {{ $t('commun.enregistrer_brouillon') }}
                    </button>
                    <button type="button" class="button-submit" @click="envoyerAtelier('en_attente')">
                        {{ $t('commun.soumettre_validation') }}
                    </button>
                </div>

                </form>
            </fenetre-modale>

        </main>
    </div>

    <script src="<?= ressource("js/ateliers.js") ?>"></script>
</body>

</html>
