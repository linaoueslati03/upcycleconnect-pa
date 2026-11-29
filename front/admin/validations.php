<?php
/**
 * Back-office : validation des offres proposées par les salariés.
 *
 * Formations, ateliers et événements en attente, filtrables par type, à valider ou à refuser avec un motif.
 * Accès : administrateur uniquement (admin/inclus/espace.php) ; l'API refuse aussi ces routes aux autres rôles.
 * Données : GET /api/admin/validations, PUT /api/validations/{type}/{id}.
 *
 * @see js/validations.js
 */
require "inclus/espace.php";
$titrePage = "nav.validations";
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
                <h1>{{ $t('admin.validations.titre') }}</h1>
            </div>

            <p class="discret">{{ $t('admin.validations.explication') }}</p>
            <p v-if="erreur" class="erreur">{{ erreur }}</p>
            <p v-if="succes" class="succes">{{ succes }}</p>

            <!-- Filtre par type d'offre -->
            <div class="filtres">
                <button v-for="filtre in filtres" :key="filtre.valeur"
                    class="pill" :class="{ active: filtreType === filtre.valeur }"
                    @click="filtreType = filtre.valeur">
                    {{ $t(filtre.nom) }} ({{ compter(filtre.valeur) }})
                </button>
            </div>

            <p v-if="offresFiltrees.length === 0">{{ $t('admin.validations.aucune') }}</p>

            <!-- Une fiche par offre en attente -->
            <section v-for="o in offresFiltrees" :key="o.type + o.id" class="carte fiche-validation">
                <span class="badge-statut" :class="'type-' + o.type">{{ $t('admin.validations.type.' + o.type) }}</span>
                <h2>{{ o.titre }}</h2>
                <p class="discret">{{ $t('admin.validations.propose_par', { nom: o.createur, date: formaterDate(o.created_at) }) }}</p>

                <ul class="details-offre">
                    <li><strong>{{ $t('commun.date_debut') }} :</strong> {{ formaterDateHeure(o.date_debut) }}</li>
                    <li v-if="o.date_fin"><strong>{{ $t('commun.date_fin') }} :</strong> {{ formaterDateHeure(o.date_fin) }}</li>
                    <li><strong>{{ $t('commun.lieu') }} :</strong> {{ o.lieu || $t('commun.non_precisee') }}<template v-if="o.site"> ({{ o.site }})</template></li>
                    <li v-if="o.type === 'formation'"><strong>{{ $t('admin.validations.places') }} :</strong> {{ o.nb_places ?? '—' }}</li>
                    <li v-if="o.type === 'formation'"><strong>{{ $t('commun.tarif') }} :</strong> {{ o.tarif ? o.tarif + ' €' : $t('commun.gratuit') }}</li>
                </ul>

                <p class="description-offre">{{ o.description || '—' }}</p>

                <div class="boutons-formulaire">
                    <button class="button-submit" @click="decider(o, 'valider')">{{ $t('commun.valider') }}</button>
                    <button class="lien-action lien-supprimer" @click="commencerRefus(o)">{{ $t('commun.refuser') }}</button>
                </div>
            </section>

            <!-- Fenêtre modale : motif du refus -->
            <fenetre-modale :ouverte="refus.ouvert" :titre="$t('commun.refuser') + (refus.offre ? ' · ' + refus.offre.titre : '')" @fermer="annulerRefus">
                <form @submit.prevent="decider(refus.offre, 'refuser')">
                    <div class="form-group">
                        <label for="motif-refus">{{ $t('admin.validations.motif_refus') }}</label>
                        <input id="motif-refus" type="text" v-model="refus.motif" required
                            :placeholder="$t('admin.validations.motif_exemple')">
                    </div>
                    <p v-if="erreur" class="erreur">{{ erreur }}</p>
                    <div class="form-buttons">
                        <button type="submit" class="button-submit bouton-refus">{{ $t('admin.validations.confirmer_refus') }}</button>
                        <button type="button" class="button-draft" @click="annulerRefus">{{ $t('commun.annuler') }}</button>
                    </div>
                </form>
            </fenetre-modale>

        </main>
    </div>

    <script src="<?= ressource("js/validations.js") ?>"></script>
</body>

</html>
