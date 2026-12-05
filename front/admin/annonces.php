<?php
/**
 * Back-office : modération des annonces.
 *
 * Liste les annonces par statut (à valider, en ligne, refusées, toutes) avec leurs photos et leurs
 * projets potentiels, et permet de valider ou de refuser une annonce en attente.
 * Accès : administrateur uniquement (admin/inclus/espace.php) ; l'API refuse aussi ces routes aux autres rôles.
 * Données : GET /api/admin/annonces, POST /api/annonces/{id}/valider|refuser,
 * photos via GET /api/annonces/photos/{id}.
 *
 * @see js/annonces.js
 */
require "inclus/espace.php";
$titrePage = "admin.annonces.titre";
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
                <h1>{{ $t('admin.annonces.titre') }}</h1>
            </div>

            <!-- Filtre par statut -->
            <div class="filtres">
                <button v-for="filtre in filtres" :key="filtre.valeur"
                    class="pill" :class="{ active: statutSelectionne === filtre.valeur }"
                    @click="statutSelectionne = filtre.valeur; chargerAnnonces()">
                    {{ $t(filtre.nom) }}
                </button>
            </div>

            <p v-if="erreur" class="erreur">{{ erreur }}</p>
            <p v-if="!erreur && annonces.length === 0">{{ $t('admin.annonces.aucune') }}</p>

            <!-- Liste des annonces et décisions de modération -->
            <section v-if="annonces.length > 0" class="carte">
                <table class="tableau">
                    <thead>
                        <tr>
                            <th>{{ $t('commun.titre') }}</th>
                            <th>{{ $t('admin.annonces.auteur') }}</th>
                            <th>{{ $t('commun.type') }}</th>
                            <th>{{ $t('commun.localisation') }}</th>
                            <th>{{ $t('commun.statut') }}</th>
                            <th>{{ $t('commun.actions') }}</th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr v-for="a in annonces" :key="a.id">
                            <td>
                                <strong>{{ a.titre }}</strong><br>
                                <span>{{ a.description }}</span>
                                <span v-if="a.projets_potentiels.length" class="discret projets-moderation">
                                    {{ a.projets_potentiels.map((p) => $t('annonces.projets.' + p)).join(' · ') }}
                                </span>
                                <span v-if="a.photos.length" class="photos-moderation">
                                    <a v-for="id in a.photos" :key="id" :href="urlsPhotos[id] || '#'" target="_blank" rel="noopener">
                                        <img v-if="urlsPhotos[id]" :src="urlsPhotos[id]" :alt="$t('annonces.photo_n', { n: a.photos.indexOf(id) + 1 })">
                                    </a>
                                </span>
                            </td>
                            <td>{{ a.auteur }}</td>
                            <td>
                                {{ $t('annonce.type.' + a.type) }}
                                <span v-if="a.type === 'vente'"> · {{ formaterPrix(a.prix) }}</span>
                            </td>
                            <td>{{ a.localisation }}</td>
                            <td>{{ $t('annonce.' + a.statut) }}</td>
                            <td>
                                <template v-if="a.statut === 'en_attente'">
                                    <button class="lien-action" @click="decider(a.id, 'valider')">{{ $t('commun.valider') }}</button>
                                    <button class="lien-action lien-supprimer" @click="commencerRefus(a)">{{ $t('commun.refuser') }}</button>
                                </template>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </section>

            <!-- Fenêtre modale : motif du refus, envoyé à l'auteur dans sa notification -->
            <fenetre-modale :ouverte="refus.ouvert" :titre="$t('commun.refuser') + (refus.annonce ? ' · ' + refus.annonce.titre : '')" @fermer="refus.ouvert = false">
                <form @submit.prevent="decider(refus.annonce.id, 'refuser')">
                    <div class="form-group">
                        <label for="motif-refus">{{ $t('admin.validations.motif_refus') }}</label>
                        <input id="motif-refus" type="text" v-model="refus.motif" required>
                    </div>
                    <p v-if="erreur" class="erreur">{{ erreur }}</p>
                    <div class="form-buttons">
                        <button type="submit" class="button-submit bouton-refus">{{ $t('admin.validations.confirmer_refus') }}</button>
                        <button type="button" class="button-draft" @click="refus.ouvert = false">{{ $t('commun.annuler') }}</button>
                    </div>
                </form>
            </fenetre-modale>

        </main>
    </div>

    <script src="<?= ressource("js/annonces.js") ?>"></script>
</body>

</html>
