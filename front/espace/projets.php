<?php
/**
 * Mes projets d'upcycling (particuliers et professionnels).
 *
 * Créer un projet, documenter ses étapes avec des photos (avant, pendant, après), le partager dans la galerie
 * publique /projets, et, pour un professionnel, le mettre en avant avec une campagne (Contrats & facturation).
 * Les photos sont réduites dans le navigateur avant l'envoi ; celles d'un projet privé sont chargées avec le jeton.
 *
 * Rôles autorisés : particulier, professionnel.
 * Le contrôle du rôle dans le navigateur vient de espace/inclus/espace.php ; l'API vérifie aussi le rôle.
 * Feuille de style supplémentaire : projets.css.
 *
 * @see js/projets.js
 */
require "inclus/espace.php";
$titrePage = "nav.mes_projets";
$feuillesStyle[] = "../assets/css/projets.css";
?>
<!DOCTYPE html>
<html lang="fr">

<head>
    <?php include "../inclus/entete.php"; ?>
</head>

<body>
    <?php include "../inclus/navigation.php"; ?>

    <div id="app">
        <main class="mes-projets-page">

            <div class="page-header">
                <h1>{{ $t('projets.titre') }}</h1>
                <button class="btn-primary" @click="ouvrirFormulaireProjet(null)">+ {{ $t('projets.nouveau') }}</button>
            </div>
            <p class="intro-projets">{{ $t('projets.intro') }} <a href="/projets">{{ $t('projets.voir_galerie') }}</a></p>

            <p v-if="erreur && !formulaireOuvert && !etapeOuverte" class="erreur">{{ erreur }}</p>
            <p v-if="message" class="succes">{{ message }}</p>

            <p v-if="chargement" class="discret">{{ $t('commun.chargement') }}</p>
            <div v-else-if="!projets.length" class="vide-projets">
                <p>{{ $t('projets.aucun') }}</p>
                <button class="button-submit" @click="ouvrirFormulaireProjet(null)">{{ $t('projets.creer_premier') }}</button>
            </div>

            <div v-else class="mes-projets">

                <!-- Liste de mes projets -->
                <ul class="liste-mes-projets">
                    <li v-for="p in projets" :key="p.id">
                        <button type="button" class="ligne-projet" :class="{ choisi: projet && projet.id === p.id }" @click="ouvrirProjet(p.id)">
                            <span class="photo-projet vignette" :class="'fond-' + (p.materiau || 'aucun')">
                                <img v-if="p.photo_apres && urlsPhotos[p.photo_apres]" :src="urlsPhotos[p.photo_apres]" alt="">
                            </span>
                            <span class="infos-ligne-projet">
                                <span class="etiquettes">
                                    <span v-if="p.mis_en_avant" class="etiquette etiquette-avant">{{ $t('projets.mis_en_avant') }}</span>
                                    <span v-else-if="p.partage_public" class="etiquette etiquette-partage">{{ $t('projets.partage') }}</span>
                                    <span v-else class="etiquette etiquette-prive">{{ $t('projets.prive') }}</span>
                                    <span v-if="p.materiau" class="etiquette" :class="'materiau-' + p.materiau">{{ $t('categorie.' + p.materiau) }}</span>
                                </span>
                                <strong>{{ p.titre }}</strong>
                                <span class="discret">{{ $t('galerie.compte_etapes', { n: p.nb_etapes }, p.nb_etapes) }}<template v-if="p.partage_public"> · {{ $t('galerie.compte_vues', { n: p.nb_vues }, p.nb_vues) }}</template></span>
                            </span>
                        </button>
                    </li>
                </ul>

                <!-- Projet ouvert -->
                <section v-if="projet" class="detail-mon-projet">
                    <header class="entete-mon-projet">
                        <div>
                            <span class="etiquettes">
                                <span v-if="projet.mis_en_avant" class="etiquette etiquette-avant">{{ $t('projets.mis_en_avant') }}</span>
                                <span v-else-if="projet.partage_public" class="etiquette etiquette-partage">{{ $t('projets.partage') }}</span>
                                <span v-else class="etiquette etiquette-prive">{{ $t('projets.prive') }}</span>
                                <span v-if="projet.materiau" class="etiquette" :class="'materiau-' + projet.materiau">{{ $t('categorie.' + projet.materiau) }}</span>
                            </span>
                            <h2>{{ projet.titre }}</h2>
                            <p v-if="projet.description" class="description-mon-projet">{{ projet.description }}</p>
                        </div>
                        <div class="actions-mon-projet">
                            <button class="button-draft" @click="ouvrirFormulaireProjet(projet)">{{ $t('commun.modifier') }}</button>
                            <button class="button-draft" @click="basculerPartage">
                                {{ projet.partage_public ? $t('projets.ne_plus_partager') : $t('projets.partager') }}
                            </button>
                            <a v-if="projet.partage_public" class="button-draft" :href="'/projets?projet=' + projet.id">{{ $t('projets.voir_page_publique') }}</a>
                            <a v-if="estPro && projet.partage_public && !projet.mis_en_avant" class="button-submit" href="contrats">{{ $t('projets.mettre_en_avant') }}</a>
                            <button class="lien-action lien-supprimer" @click="supprimerProjet">{{ $t('projets.supprimer') }}</button>
                        </div>
                    </header>

                    <p v-if="!projet.partage_public" class="note-partage">{{ $t('projets.note_prive') }}</p>

                    <div class="entete-etapes">
                        <h3 class="titre-etapes">{{ $t('projets.etapes') }}</h3>
                        <button class="btn-primary" @click="ouvrirEtape">+ {{ $t('projets.ajouter_etape') }}</button>
                    </div>
                    <p v-if="!projet.etapes.length" class="discret">{{ $t('projets.aucune_etape_aide') }}</p>
                    <ol class="frise">
                        <li v-for="(e, i) in projet.etapes" :key="e.id" class="etape-frise">
                            <span class="numero-etape" aria-hidden="true">{{ i + 1 }}</span>
                            <div v-if="e.photos.length" class="photos-etape" :class="'nb-' + e.photos.length">
                                <span v-for="id in e.photos" :key="id" class="photo-projet" :class="'fond-' + (projet.materiau || 'aucun')">
                                    <img v-if="urlsPhotos[id]" :src="urlsPhotos[id]" :alt="e.titre">
                                </span>
                            </div>
                            <div class="texte-etape">
                                <span class="moment" :class="'moment-' + e.moment">{{ $t('projets.moments.' + e.moment) }}</span>
                                <h4>{{ e.titre || $t('projets.etape_n', { n: i + 1 }) }}</h4>
                                <p v-if="e.description">{{ e.description }}</p>
                                <span class="discret">{{ formaterDate(e.date) }}</span>
                                <button class="lien-action lien-supprimer" @click="supprimerEtape(e)">{{ $t('projets.supprimer_etape') }}</button>
                            </div>
                        </li>
                    </ol>
                </section>
            </div>

            <!-- Créer / modifier un projet -->
            <fenetre-modale :ouverte="formulaireOuvert" :titre="formulaire.id ? $t('projets.modifier') : $t('projets.nouveau')" @fermer="formulaireOuvert = false">
                <form @submit.prevent="enregistrerProjet">
                    <div class="form-group">
                        <label for="titre-projet">{{ $t('commun.titre') }}</label>
                        <input id="titre-projet" type="text" v-model="formulaire.titre" maxlength="150" required>
                    </div>
                    <div class="form-group">
                        <label for="description-projet">{{ $t('commun.description') }}</label>
                        <textarea id="description-projet" v-model="formulaire.description" maxlength="5000"></textarea>
                    </div>
                    <div class="form-group">
                        <label for="materiau-projet">{{ $t('projets.materiau') }}</label>
                        <select id="materiau-projet" v-model="formulaire.materiau">
                            <option value="">{{ $t('projets.materiau_aucun') }}</option>
                            <option v-for="code in materiaux" :key="code" :value="code">{{ $t('categorie.' + code) }}</option>
                        </select>
                    </div>
                    <fieldset class="choix-partage">
                        <legend>{{ $t('projets.qui_voit') }}</legend>
                        <label :class="{ choisi: !formulaire.partage_public }">
                            <input type="radio" name="partage" :value="false" v-model="formulaire.partage_public">
                            <span><strong>{{ $t('projets.prive') }}</strong><span class="discret">{{ $t('projets.prive_texte') }}</span></span>
                        </label>
                        <label :class="{ choisi: formulaire.partage_public }">
                            <input type="radio" name="partage" :value="true" v-model="formulaire.partage_public">
                            <span><strong>{{ $t('projets.partage') }}</strong><span class="discret">{{ $t('projets.partage_texte') }}</span></span>
                        </label>
                    </fieldset>
                    <p v-if="erreur" class="erreur">{{ erreur }}</p>
                    <div class="form-buttons">
                        <button type="submit" class="button-submit" :disabled="envoi">{{ formulaire.id ? $t('commun.enregistrer') : $t('projets.creer') }}</button>
                        <button type="button" class="button-draft" @click="formulaireOuvert = false">{{ $t('commun.annuler') }}</button>
                    </div>
                </form>
            </fenetre-modale>

            <!-- Ajouter une étape, avec ses photos -->
            <fenetre-modale :ouverte="etapeOuverte" :titre="$t('projets.ajouter_etape') + (projet ? ' · ' + projet.titre : '')" @fermer="fermerEtape">
                <form @submit.prevent="ajouterEtape">
                    <fieldset class="choix-moment">
                        <legend>{{ $t('projets.moment') }}</legend>
                        <label v-for="m in moments" :key="m" :class="{ choisi: nouvelleEtape.moment === m }">
                            <input type="radio" name="moment" :value="m" v-model="nouvelleEtape.moment">
                            {{ $t('projets.moments.' + m) }}
                        </label>
                    </fieldset>
                    <div class="form-group">
                        <label for="titre-etape">{{ $t('commun.titre') }}</label>
                        <input id="titre-etape" type="text" v-model="nouvelleEtape.titre" maxlength="120" required
                            :placeholder="$t('projets.titre_etape_exemple')">
                    </div>
                    <div class="form-group">
                        <label for="description-etape">{{ $t('projets.ce_que_vous_avez_fait') }}</label>
                        <textarea id="description-etape" v-model="nouvelleEtape.description" maxlength="5000"></textarea>
                    </div>
                    <div class="form-group">
                        <span class="label-photos">{{ $t('projets.photos') }}</span>
                        <input v-if="nouvelleEtape.photos.length < photosMax" id="photos-etape" class="champ-cache" type="file"
                            accept="image/jpeg,image/png,image/webp" multiple @change="choisirPhotos">
                        <label v-if="nouvelleEtape.photos.length < photosMax" for="photos-etape" class="zone-depot"
                            :class="{ survol: survol }" @dragover.prevent="survol = true" @dragleave="survol = false" @drop.prevent="deposer">
                            <strong>{{ $t('projets.glisser_photos') }}</strong>
                            <span class="discret">{{ $t('projets.formats_photos', { max: photosMax }) }}</span>
                        </label>
                        <ul v-if="nouvelleEtape.photos.length" class="apercus">
                            <li v-for="(p, i) in nouvelleEtape.photos" :key="p.url">
                                <img :src="p.url" alt="">
                                <button type="button" :aria-label="$t('projets.retirer_photo')" @click="retirerPhoto(i)">×</button>
                            </li>
                        </ul>
                    </div>
                    <p v-if="erreur" class="erreur">{{ erreur }}</p>
                    <div class="form-buttons">
                        <button type="submit" class="button-submit" :disabled="envoi || preparation">
                            {{ envoi ? $t('projets.envoi_en_cours') : $t('projets.ajouter_etape') }}
                        </button>
                        <button type="button" class="button-draft" @click="fermerEtape">{{ $t('commun.annuler') }}</button>
                    </div>
                </form>
            </fenetre-modale>

        </main>
    </div>

    <script src="<?= ressource("js/projets.js") ?>"></script>
</body>

</html>
