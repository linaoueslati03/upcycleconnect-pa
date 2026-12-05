<?php
/**
 * Mes annonces : déposer ou modifier une annonce et suivre ses annonces.
 *
 * Déposer ou modifier une annonce (photos, matériau, projets potentiels), suivre sa validation,
 * voir qui a réservé un don et le marquer comme cédé. Une annonce pas encore validée n'a pas de photo
 * publique : ses photos sont chargées avec le jeton.
 *
 * Rôles autorisés : particulier et professionnel (le professionnel peut ensuite sponsoriser ses annonces, voir contrats.php).
 * Le contrôle du rôle dans le navigateur vient de espace/inclus/espace.php ; l'API vérifie aussi le rôle.
 * Feuilles de style supplémentaires : projets.css et annonces.css.
 *
 * @see js/mes-annonces.js
 */
require "inclus/espace.php";
$titrePage = "nav.mes_annonces";
$feuillesStyle[] = "../assets/css/projets.css";
$feuillesStyle[] = "../assets/css/annonces.css";
?>
<!DOCTYPE html>
<html lang="fr">

<head>
    <?php include "../inclus/entete.php"; ?>
</head>

<body>
    <?php include "../inclus/navigation.php"; ?>

    <div id="app">
        <main class="page-annonces">

            <div class="page-header">
                <h1>{{ $t('nav.mes_annonces') }}</h1>
                <button class="btn-primary" @click="ouvrirNouveau">+ {{ $t('annonces.nouvelle') }}</button>
            </div>

            <p v-if="erreurListe" class="erreur">{{ erreurListe }}</p>
            <p v-if="message" class="succes">{{ message }}</p>
            <p v-if="!chargement && annonces.length === 0" class="vide-annonces">{{ $t('annonces.aucune_mienne') }}</p>

            <!-- Liste de mes annonces -->
            <ul class="mes-annonces-liste">
                <li v-for="a in annonces" :key="a.id" class="ma-annonce">
                    <span class="photo-projet vignette-annonce" :class="'fond-' + (a.categorie || 'aucun')">
                        <img v-if="a.photo && urlsPhotos[a.photo]" :src="urlsPhotos[a.photo]" alt="">
                    </span>
                    <div class="infos-ma-annonce">
                        <span class="etiquettes">
                            <span class="etiquette" :class="'statut-' + a.statut">{{ $t('annonce.' + a.statut) }}</span>
                            <span v-if="a.categorie" class="etiquette" :class="'materiau-' + a.categorie">{{ $t('categorie.' + a.categorie) }}</span>
                        </span>
                        <strong>{{ a.titre }}</strong>
                        <span class="discret">
                            {{ a.type === 'don' ? $t('annonces.types_court.don') : formaterPrix(a.prix) }} · {{ a.localisation || $t('commun.non_precisee') }}
                            · {{ $t('annonces.compte_photos', { n: a.nb_photos }, a.nb_photos) }}
                        </span>
                        <p v-if="a.reservee_par" class="reservation-don">
                            <strong>{{ $t('annonces.reserve_par') }}</strong> {{ a.reservee_par }}
                        </p>
                    </div>
                    <div class="actions-ma-annonce">
                        <button v-if="a.statut !== 'cedee'" class="button-draft" @click="modifier(a)">{{ $t('commun.modifier') }}</button>
                        <button v-if="['en_ligne', 'reservee'].includes(a.statut)" class="button-submit" @click="marquerCedee(a)">{{ $t('annonces.marquer_cedee') }}</button>
                        <button v-if="a.reservee_par" class="button-draft" @click="annulerReservation(a)">{{ $t('annonces.annuler_reservation') }}</button>
                        <a v-if="['en_ligne', 'reservee'].includes(a.statut)" class="lien-action" :href="'annonces?annonce=' + a.id">{{ $t('annonces.voir_annonce') }}</a>
                        <button class="lien-action lien-supprimer" @click="supprimer(a.id)">{{ $t('commun.supprimer') }}</button>
                    </div>
                </li>
            </ul>

            <!-- Fenêtre modale : déposer ou modifier une annonce -->
            <fenetre-modale :ouverte="formulaireOuvert" :titre="formulaire.id ? $t('annonces.modifier') : $t('annonces.deposer')" @fermer="fermerFormulaire">
                <form @submit.prevent="enregistrer">
                    <div class="form-group">
                        <label for="titre">{{ $t('commun.titre') }}</label>
                        <input id="titre" type="text" v-model="formulaire.titre" required>
                    </div>

                    <div class="form-group">
                        <label for="description">{{ $t('commun.description') }}</label>
                        <textarea id="description" v-model="formulaire.description"></textarea>
                    </div>

                    <div class="form-group">
                        <label for="type">{{ $t('commun.type') }}</label>
                        <select id="type" v-model="formulaire.type">
                            <option value="don">{{ $t('annonce.type.don') }}</option>
                            <option value="vente">{{ $t('annonce.type.vente') }}</option>
                        </select>
                    </div>

                    <div v-if="formulaire.type === 'vente'" class="form-group">
                        <label for="prix">{{ $t('commun.prix') }} (€)</label>
                        <input id="prix" type="number" min="0.01" step="0.01" v-model.number="formulaire.prix" required>
                    </div>

                    <div class="form-group">
                        <label for="categorie">{{ $t('annonces.categorie_materiau') }}</label>
                        <select id="categorie" v-model="formulaire.categorie_id">
                            <option :value="null">{{ $t('commun.non_precisee') }}</option>
                            <option v-for="c in categoriesProposees" :key="c.id" :value="c.id">{{ $t('categorie.' + c.code, c.libelle) }}</option>
                        </select>
                    </div>

                    <fieldset class="choix-projets">
                        <legend>{{ $t('annonces.projets_potentiels') }} <span class="discret">{{ $t('annonces.projets_max', { n: projetsMax }) }}</span></legend>
                        <label v-for="p in projets" :key="p" :class="{ choisi: formulaire.projets_potentiels.includes(p) }">
                            <input type="checkbox" :value="p" v-model="formulaire.projets_potentiels"
                                :disabled="!formulaire.projets_potentiels.includes(p) && formulaire.projets_potentiels.length >= projetsMax">
                            {{ $t('annonces.projets.' + p) }}
                        </label>
                    </fieldset>

                    <div class="form-group">
                        <label for="localisation">{{ $t('commun.localisation') }}</label>
                        <input id="localisation" type="text" v-model="formulaire.localisation" list="lieux-connus" :placeholder="$t('annonces.exemple_localisation')">
                        <datalist id="lieux-connus">
                            <option v-for="lieu in lieux" :key="lieu" :value="lieu"></option>
                        </datalist>
                    </div>

                    <div class="form-group">
                        <span class="label-photos">{{ $t('projets.photos') }}</span>
                        <ul v-if="photosExistantes.length || nouvellesPhotos.length" class="apercus">
                            <li v-for="id in photosExistantes" :key="'e' + id">
                                <img v-if="urlsPhotos[id]" :src="urlsPhotos[id]" alt="">
                                <button type="button" :aria-label="$t('projets.retirer_photo')" @click="retirerPhotoExistante(id)">×</button>
                            </li>
                            <li v-for="(p, i) in nouvellesPhotos" :key="p.url">
                                <img :src="p.url" alt="">
                                <button type="button" :aria-label="$t('projets.retirer_photo')" @click="retirerNouvellePhoto(i)">×</button>
                            </li>
                        </ul>
                        <template v-if="photosExistantes.length + nouvellesPhotos.length < photosMax">
                            <input id="photos-annonce" class="champ-cache" type="file" accept="image/jpeg,image/png,image/webp" multiple @change="choisirPhotos">
                            <label for="photos-annonce" class="zone-depot" :class="{ survol: survol }"
                                @dragover.prevent="survol = true" @dragleave="survol = false" @drop.prevent="deposer">
                                <strong>{{ $t('projets.glisser_photos') }}</strong>
                                <span class="discret">{{ $t('projets.formats_photos', { max: photosMax }) }}</span>
                            </label>
                        </template>
                        <p v-if="formulaire.id && formulaire.statut === 'en_ligne'" class="discret">{{ $t('annonces.photos_revalidation') }}</p>
                    </div>

                    <div v-if="formulaire.id && statutsAnnonce.includes(formulaire.statut)" class="form-group">
                        <label for="statut">{{ $t('commun.statut') }}</label>
                        <select id="statut" v-model="formulaire.statut">
                            <option v-for="statut in statutsAnnonce" :key="statut" :value="statut">{{ $t('annonce.' + statut) }}</option>
                        </select>
                    </div>

                    <p v-if="erreur" class="erreur">{{ erreur }}</p>

                    <div class="form-buttons">
                        <button type="submit" class="button-submit" :disabled="envoi || preparation">{{ envoi ? $t('projets.envoi_en_cours') : $t('commun.enregistrer') }}</button>
                        <button type="button" class="button-draft" @click="fermerFormulaire">{{ $t('commun.annuler') }}</button>
                    </div>
                </form>
            </fenetre-modale>

        </main>
    </div>

    <script src="<?= ressource("js/mes-annonces.js") ?>"></script>
</body>

</html>
