<?php
/**
 * Annonces (particuliers et professionnels), présentées comme un site de petites annonces.
 *
 * Recherche et filtres (type, matériau, projet potentiel, lieu, prix), grille de cartes avec photo,
 * « Voir plus », fiche détaillée (à droite sur grand écran, en plein écran sinon) avec photos, vendeur et action
 * (acheter une vente, réserver un don). Onglet « Mes objets » : dons réservés ou reçus et objets achetés
 * (avec facture).
 * Seul le particulier voit le bouton « Déposer une annonce » (page mes-annonces).
 *
 * Rôles autorisés : particulier, professionnel.
 * Le contrôle du rôle dans le navigateur vient de espace/inclus/espace.php ; l'API vérifie aussi le rôle.
 * Feuilles de style supplémentaires : projets.css et annonces.css.
 *
 * @see js/annonces.js
 */
require "inclus/espace.php";
$titrePage = "nav.annonces";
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
                <h1>{{ $t('nav.annonces') }}</h1>
                <a v-if="roleConnecte() === 'particulier' || roleConnecte() === 'professionnel'" class="btn-primary" href="mes-annonces">{{ $t('annonces.deposer') }}</a>
            </div>

            <div class="onglets-annonces" role="tablist">
                <button type="button" role="tab" :aria-selected="onglet === 'toutes'" :class="{ actif: onglet === 'toutes' }" @click="changerOnglet('toutes')">
                    {{ $t('annonces.onglets.toutes') }}
                </button>
                <button type="button" role="tab" :aria-selected="onglet === 'objets'" :class="{ actif: onglet === 'objets' }" @click="changerOnglet('objets')">
                    {{ $t('annonces.onglets.objets') }} <span class="compte">{{ objets.length }}</span>
                </button>
            </div>

            <!-- Recherche et filtres -->
            <div v-if="onglet === 'toutes'" class="filtres-annonces">
                <input id="recherche-annonces" type="search" v-model="filtres.q" @input="filtrerPlusTard"
                    :placeholder="$t('annonces.rechercher')" :aria-label="$t('annonces.rechercher')">

                <div class="ligne-filtres" role="group" :aria-label="$t('commun.type')">
                    <button v-for="t in ['', 'don', 'vente']" :key="'type' + t" type="button" :class="{ actif: filtres.type === t }"
                        @click="filtrer('type', t)">{{ t ? $t('annonces.types.' + t) : $t('commun.tous') }}</button>
                    <span class="separateur" aria-hidden="true"></span>
                    <select id="lieu-annonces" v-model="filtres.lieu" @change="filtrer()" :aria-label="$t('commun.localisation')">
                        <option value="">{{ $t('annonces.tous_lieux') }}</option>
                        <option v-for="lieu in lieux" :key="lieu" :value="lieu">{{ lieu }}</option>
                    </select>
                    <select id="prix-annonces" v-model="filtres.prix_max" @change="filtrer()" :aria-label="$t('annonces.prix_max')">
                        <option value="">{{ $t('annonces.tous_prix') }}</option>
                        <option v-for="p in [10, 25, 50, 100]" :key="p" :value="String(p)">{{ $t('annonces.jusqua', { prix: formaterPrix(p) }) }}</option>
                    </select>
                    <select id="tri-annonces" v-model="filtres.tri" @change="filtrer()" :aria-label="$t('annonces.trier')">
                        <option v-for="t in ['recentes', 'prix_asc', 'prix_desc']" :key="t" :value="t">{{ $t('annonces.tris.' + t) }}</option>
                    </select>
                </div>

                <div class="ligne-filtres" role="group" :aria-label="$t('annonces.categorie_materiau')">
                    <span class="nom-filtre">{{ $t('annonces.materiau') }}</span>
                    <button v-for="code in materiaux" :key="code" type="button" :class="['materiau-' + code, { actif: filtres.materiau === code }]"
                        @click="filtrer('materiau', filtres.materiau === code ? '' : code)">{{ $t('categorie.' + code) }}</button>
                </div>

                <div class="ligne-filtres" role="group" :aria-label="$t('annonces.projet_potentiel')">
                    <span class="nom-filtre">{{ $t('annonces.pour_faire') }}</span>
                    <button v-for="p in projets" :key="p" type="button" :class="{ actif: filtres.projet === p }"
                        @click="filtrer('projet', filtres.projet === p ? '' : p)">{{ $t('annonces.projets.' + p) }}</button>
                </div>

                <p class="compteur-annonces">
                    <strong>{{ $t('annonces.compte', { n: total }, total) }}</strong>
                    <button v-if="filtresActifs" type="button" class="lien-action" @click="effacerFiltres">{{ $t('catalogue.effacer_filtres') }}</button>
                </p>
            </div>

            <p v-if="erreur" class="erreur">{{ erreur }}</p>

            <div class="mise-en-page-annonces" :class="{ 'avec-fiche': fiche }">
                <div class="resultats">
                    <p v-if="chargement" class="discret">{{ $t('commun.chargement') }}</p>
                    <p v-else-if="!annoncesAffichees.length" class="vide-annonces">
                        {{ onglet === 'objets' ? $t('annonces.aucun_objet') : $t('annonces.aucune') }}
                    </p>

                    <ul class="grille-annonces-espace">
                        <li v-for="a in annoncesAffichees" :key="a.id">
                            <button type="button" class="carte-annonce-espace" :class="{ choisie: fiche && fiche.id === a.id }" @click="ouvrir(a.id)">
                                <span class="photo-projet photo-annonce" :class="'fond-' + (a.categorie || 'aucun')">
                                    <img v-if="a.photo" :src="photo(a.photo)" alt="" loading="lazy">
                                    <span class="prix-photo" :class="{ don: a.type === 'don' }">{{ a.type === 'don' ? $t('annonces.types_court.don') : formaterPrix(a.prix) }}</span>
                                    <span v-if="a.a_la_une" class="etiquette etiquette-avant etiquette-flottante">{{ $t('a_la_une.badge') }}</span>
                                    <span v-if="a.nb_photos > 1" class="nb-photos">{{ a.nb_photos }}</span>
                                    <span v-if="a.etat_objet" class="etat-objet" :class="'etat-' + a.etat_objet">{{ $t('annonces.etats_objet.' + a.etat_objet) }}</span>
                                </span>
                                <span class="corps-annonce">
                                    <span class="titre-annonce">{{ a.titre }}</span>
                                    <span v-if="a.categorie" class="etiquette" :class="'materiau-' + a.categorie">{{ $t('categorie.' + a.categorie) }}</span>
                                    <span class="discret">{{ a.localisation || $t('commun.non_precisee') }} · {{ ilYA(a.date_creation) }}</span>
                                </span>
                            </button>
                        </li>
                    </ul>

                    <div v-if="onglet === 'toutes' && annonces.length < total" class="voir-plus">
                        <button type="button" class="button-draft" :disabled="chargementSuite" @click="voirPlus">
                            {{ chargementSuite ? $t('commun.chargement') : $t('annonces.voir_plus', { n: total - annonces.length }) }}
                        </button>
                    </div>
                </div>

                <!-- Fiche détaillée -->
                <section v-if="fiche" class="fiche-annonce" :aria-label="fiche.titre">
                    <button type="button" class="fermer-fiche" :aria-label="$t('commun.fermer')" @click="fermer">×</button>

                    <div class="galerie-annonce">
                        <span class="photo-projet photo-principale" :class="'fond-' + (fiche.categorie || 'aucun')">
                            <img v-if="fiche.photos.length" :src="photo(fiche.photos[photoActive])" :alt="fiche.titre">
                        </span>
                        <div v-if="fiche.photos.length > 1" class="miniatures">
                            <button v-for="(id, i) in fiche.photos" :key="id" type="button" class="photo-projet" :class="{ active: i === photoActive }"
                                :aria-label="$t('annonces.photo_n', { n: i + 1 })" @click="photoActive = i">
                                <img :src="photo(id)" alt="">
                            </button>
                        </div>
                    </div>

                    <div class="prix-fiche" :class="{ don: fiche.type === 'don' }">{{ fiche.type === 'don' ? $t('annonces.don_gratuit') : formaterPrix(fiche.prix) }}</div>
                    <h2>{{ fiche.titre }}</h2>

                    <div class="etiquettes">
                        <span v-if="fiche.a_la_une" class="etiquette etiquette-avant">{{ $t('a_la_une.badge') }}</span>
                        <span v-if="fiche.categorie" class="etiquette" :class="'materiau-' + fiche.categorie">{{ $t('categorie.' + fiche.categorie) }}</span>
                    </div>

                    <dl class="faits-annonce">
                        <dt>{{ $t('commun.localisation') }}</dt>
                        <dd>{{ fiche.localisation || $t('commun.non_precisee') }}</dd>
                        <dt>{{ $t('annonces.publiee_le') }}</dt>
                        <dd>{{ formaterDate(fiche.date_creation) }}</dd>
                        <template v-if="fiche.projets_potentiels.length">
                            <dt>{{ $t('annonces.pour_faire') }}</dt>
                            <dd class="projets-fiche">
                                <span v-for="p in fiche.projets_potentiels" :key="p" class="projet-potentiel">{{ $t('annonces.projets.' + p) }}</span>
                            </dd>
                        </template>
                    </dl>

                    <p class="description-annonce">{{ fiche.description || $t('annonces.pas_de_description') }}</p>

                    <div class="vendeur-annonce">
                        <span class="initiales-auteur grand" :class="fiche.role_vendeur === 'professionnel' ? 'role-artisan' : ''">{{ initiales(fiche.vendeur) }}</span>
                        <span>
                            <strong>{{ fiche.vendeur }}</strong>
                            <span v-if="fiche.role_vendeur === 'professionnel'" class="badge-role">{{ $t('forums.roles.artisan') }}</span>
                            <span class="discret ligne">{{ $t('forums.membre_depuis', { date: moisAnnee(fiche.membre_depuis) }) }}</span>
                            <span class="discret ligne">{{ $t('annonces.compte_en_ligne', { n: fiche.nb_annonces_vendeur }, fiche.nb_annonces_vendeur) }}</span>
                        </span>
                    </div>

                    <!-- Action selon l'annonce -->
                    <div class="action-fiche">
                        <p v-if="erreurAction" class="erreur">{{ erreurAction }}</p>
                        <template v-if="fiche.mienne">
                            <p class="discret">{{ $t('annonces.votre_objet') }}</p>
                            <a class="button-draft" href="mes-annonces">{{ $t('nav.mes_annonces') }}</a>
                        </template>
                        <template v-else-if="fiche.reservee_par_moi">
                            <p class="succes">✓ {{ $t('annonces.reserve_par_vous') }}</p>
                            <button type="button" class="button-draft" :disabled="envoi" @click="annulerReservation">{{ $t('annonces.annuler_reservation') }}</button>
                        </template>
                        <template v-else-if="fiche.etat_objet">
                            <p class="succes">✓ {{ $t('annonces.etat_fiche.' + fiche.etat_objet) }}</p>
                            <button v-if="fiche.facture_id" type="button" class="button-draft" @click="voirFacture">{{ $t('annonces.voir_facture') }}</button>
                        </template>
                        <p v-else-if="fiche.statut !== 'en_ligne'" class="discret">{{ $t('annonces.plus_disponible') }}</p>
                        <button v-else-if="fiche.type === 'vente'" type="button" class="button-submit" :disabled="envoi" @click="acheter">
                            {{ $t('annonces.acheter', { prix: formaterPrix(fiche.prix) }) }}
                        </button>
                        <template v-else>
                            <button type="button" class="button-submit" :disabled="envoi" @click="reserver">{{ $t('annonces.reserver') }}</button>
                            <p class="discret">{{ $t('annonces.reserver_aide') }}</p>
                        </template>
                    </div>
                </section>
            </div>

        </main>
    </div>

    <script src="<?= ressource("js/annonces.js") ?>"></script>
</body>

</html>
