<?php /**
 * Galerie publique des projets d'upcycling partagés (sujet : « partager leurs créations avec la communauté »).
 * Deux vues sur la même page : la galerie (/projets) et un projet (/projets?projet=12). Ouverte à tous.
 * Scripts : assets/js/vitrine.js (connexion, langue) et assets/js/galerie-projets.js (GET /api/projets et
 * GET /api/projets/{id}). Le bandeau commun est inclus/bandeau-public.php.
 */ ?>
<?php require_once __DIR__ . "/inclus/ressource.php"; ?>
<!DOCTYPE html>
<html lang="fr">

<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title data-titre="galerie.titre_page">UpcycleConnect</title>
    <link rel="preconnect" href="https://fonts.googleapis.com">
    <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
    <link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600&family=Merriweather:wght@400;700&family=Poppins:wght@500;600;700&display=swap">
    <!-- Drapeaux des langues : bibliothèque flag-icons (licence MIT) -->
    <link rel="stylesheet" href="https://cdnjs.cloudflare.com/ajax/libs/flag-icons/7.2.3/css/flag-icons.min.css">
    <link rel="stylesheet" href="<?= ressource("assets/css/style.css") ?>">
    <link rel="stylesheet" href="<?= ressource("assets/css/accueil.css") ?>">
    <link rel="stylesheet" href="<?= ressource("assets/css/pages-publiques.css") ?>">
    <link rel="stylesheet" href="<?= ressource("assets/css/projets.css") ?>">
    <script src="<?= ressource("assets/js/config.js") ?>"></script>
    <script src="https://unpkg.com/vue@3.5.13/dist/vue.global.prod.js"></script>
    <script src="https://unpkg.com/vue-i18n@11.4.12/dist/vue-i18n.global.prod.js"></script>
    <script src="<?= ressource("assets/js/api.js") ?>"></script>
</head>

<body class="page-accueil page-publique page-projets">

    <div id="app">

        <?php $pagePublique = "projets"; $titrePublic = "galerie.titre"; $sousTitrePublic = "galerie.sous_titre"; ?>
        <?php include "inclus/bandeau-public.php"; ?>

        <main>
            <div class="contenu galerie">

                <!-- ===== Galerie ===== -->
                <template v-if="!projetOuvert">
                    <div class="barre-galerie">
                        <input id="recherche-projets" type="search" v-model="recherche" @input="rechercherPlusTard"
                            :placeholder="$t('galerie.rechercher')" :aria-label="$t('galerie.rechercher')">
                        <a v-if="connecte" class="bouton-vitrine bouton-plein" href="/espace/projets">{{ $t('galerie.mes_projets') }}</a>
                    </div>
                    <div class="filtres-materiaux" role="group" :aria-label="$t('galerie.filtrer')">
                        <button type="button" :class="{ actif: !materiau }" @click="choisirMateriau('')">{{ $t('commun.tous') }}</button>
                        <button v-for="code in materiaux" :key="code" type="button" :class="['materiau-' + code, { actif: materiau === code }]"
                            @click="choisirMateriau(code)">{{ $t('categorie.' + code) }}</button>
                    </div>

                    <p v-if="chargement" class="message-vitrine">{{ $t('commun.chargement') }}</p>
                    <p v-else-if="erreur" class="message-vitrine">{{ $t('galerie.erreur_chargement') }}</p>
                    <p v-else-if="!liste.projets.length" class="message-vitrine">
                        {{ recherche || materiau ? $t('galerie.aucun_resultat') : $t('galerie.aucun') }}
                    </p>

                    <template v-else>
                        <!-- Projet mis en avant (campagne d'un artisan) : en grand, en tête de la première page -->
                        <a v-if="vedette" class="vedette" :href="'/projets?projet=' + vedette.id" @click.prevent="ouvrirProjet(vedette.id)">
                            <span class="duo-photos">
                                <span class="photo-projet" :class="'fond-' + (vedette.materiau || 'aucun')">
                                    <img v-if="vedette.photo_avant" :src="photo(vedette.photo_avant)" alt="" loading="lazy">
                                    <span class="legende-photo">{{ $t('projets.moments.avant') }}</span>
                                </span>
                                <span class="photo-projet" :class="'fond-' + (vedette.materiau || 'aucun')">
                                    <img v-if="vedette.photo_apres" :src="photo(vedette.photo_apres)" alt="" loading="lazy">
                                    <span class="legende-photo">{{ $t('projets.moments.apres') }}</span>
                                </span>
                            </span>
                            <span class="texte-vedette">
                                <span class="etiquettes">
                                    <span class="etiquette etiquette-avant">{{ $t('projets.mis_en_avant') }}</span>
                                    <span v-if="vedette.materiau" class="etiquette" :class="'materiau-' + vedette.materiau">{{ $t('categorie.' + vedette.materiau) }}</span>
                                </span>
                                <span class="titre-vedette">{{ vedette.titre }}</span>
                                <span v-if="vedette.description" class="description-vedette">{{ vedette.description }}</span>
                                <span class="auteur-projet">
                                    <span class="initiales-auteur" :class="'role-' + groupeRole(vedette.role_auteur)">{{ initiales(vedette.auteur) }}</span>
                                    <strong>{{ vedette.auteur }}</strong>
                                    <span v-if="groupeRole(vedette.role_auteur) === 'artisan'" class="badge-role">{{ $t('forums.roles.artisan') }}</span>
                                </span>
                                <span class="discret">{{ $t('galerie.compte_etapes', { n: vedette.nb_etapes }, vedette.nb_etapes) }}</span>
                            </span>
                        </a>

                        <ul class="grille-projets">
                            <li v-for="p in projetsGrille" :key="p.id">
                                <a class="carte-projet" :href="'/projets?projet=' + p.id" @click.prevent="ouvrirProjet(p.id)">
                                    <span class="couverture" :class="{ simple: !p.photo_avant || p.photo_avant === p.photo_apres }">
                                        <span v-if="p.photo_avant && p.photo_avant !== p.photo_apres" class="photo-projet" :class="'fond-' + (p.materiau || 'aucun')">
                                            <img :src="photo(p.photo_avant)" alt="" loading="lazy">
                                            <span class="legende-photo">{{ $t('projets.moments.avant') }}</span>
                                        </span>
                                        <span class="photo-projet" :class="'fond-' + (p.materiau || 'aucun')">
                                            <img v-if="p.photo_apres" :src="photo(p.photo_apres)" alt="" loading="lazy">
                                            <span v-if="p.photo_avant && p.photo_avant !== p.photo_apres" class="legende-photo">{{ $t('projets.moments.apres') }}</span>
                                        </span>
                                        <span v-if="p.mis_en_avant" class="etiquette etiquette-avant etiquette-flottante">{{ $t('projets.mis_en_avant') }}</span>
                                    </span>
                                    <span class="corps-carte">
                                        <span v-if="p.materiau" class="etiquette" :class="'materiau-' + p.materiau">{{ $t('categorie.' + p.materiau) }}</span>
                                        <span class="titre-carte">{{ p.titre }}</span>
                                        <span class="auteur-projet">
                                            <span class="initiales-auteur" :class="'role-' + groupeRole(p.role_auteur)">{{ initiales(p.auteur) }}</span>
                                            {{ p.auteur }}
                                            <span v-if="groupeRole(p.role_auteur) === 'artisan'" class="badge-role">{{ $t('forums.roles.artisan') }}</span>
                                        </span>
                                    </span>
                                    <span class="pied-carte">
                                        <span>{{ $t('galerie.compte_etapes', { n: p.nb_etapes }, p.nb_etapes) }}</span>
                                        <span>{{ dateCourte(p.date_creation) }}</span>
                                    </span>
                                </a>
                            </li>
                        </ul>

                        <nav v-if="nombrePages > 1" class="pagination-galerie" :aria-label="$t('galerie.pages')">
                            <button type="button" class="bouton-vitrine bouton-contour-sombre" :disabled="page <= 1"
                                @click="changerPage(page - 1)">{{ $t('commun.precedent') }}</button>
                            <span>{{ $t('forums.page', { page, total: nombrePages }) }}</span>
                            <button type="button" class="bouton-vitrine bouton-contour-sombre" :disabled="page >= nombrePages"
                                @click="changerPage(page + 1)">{{ $t('commun.suivant') }}</button>
                        </nav>
                    </template>

                    <div v-if="!connecte && !chargement" class="encadre-invitation">
                        <div>
                            <strong>{{ $t('galerie.invitation.titre') }}</strong>
                            <p>{{ $t('galerie.invitation.texte') }}</p>
                        </div>
                        <div class="actions-encadre">
                            <a class="bouton-vitrine bouton-contour-sombre" :href="lienConnexion">{{ $t('connexion.se_connecter') }}</a>
                            <a class="bouton-vitrine bouton-plein" :href="lienInscription">{{ $t('connexion.creer_compte') }}</a>
                        </div>
                    </div>
                </template>

                <!-- ===== Un projet ===== -->
                <template v-else>
                    <nav class="fil-ariane" :aria-label="$t('forums.fil_ariane')">
                        <a href="/projets" @click.prevent="revenirALaGalerie">{{ $t('galerie.titre_page') }}</a>
                        <template v-if="detail && detail.materiau">
                            <span aria-hidden="true">›</span>
                            <a :href="'/projets?materiau=' + detail.materiau" @click.prevent="revenirALaGalerie(detail.materiau)">{{ $t('categorie.' + detail.materiau) }}</a>
                        </template>
                        <template v-if="detail">
                            <span aria-hidden="true">›</span>
                            <span aria-current="page">{{ detail.titre }}</span>
                        </template>
                    </nav>

                    <p v-if="chargement" class="message-vitrine">{{ $t('commun.chargement') }}</p>
                    <p v-else-if="!detail" class="message-vitrine">{{ $t('galerie.introuvable') }}</p>

                    <article v-else class="projet">
                        <header class="entete-projet">
                            <span class="etiquettes">
                                <span v-if="detail.mis_en_avant" class="etiquette etiquette-avant">{{ $t('projets.mis_en_avant') }}</span>
                                <span v-if="detail.materiau" class="etiquette" :class="'materiau-' + detail.materiau">{{ $t('categorie.' + detail.materiau) }}</span>
                            </span>
                            <h2>{{ detail.titre }}</h2>
                            <span class="discret">{{ $t('galerie.publie_le', { date: dateLongue(detail.date_creation) }) }} · {{ $t('galerie.compte_vues', { n: detail.nb_vues }, detail.nb_vues) }}</span>
                        </header>

                        <div v-if="detail.photo_avant || detail.photo_apres" class="avant-apres" :class="{ simple: detail.photo_avant === detail.photo_apres }">
                            <a v-if="detail.photo_avant && detail.photo_avant !== detail.photo_apres" class="photo-projet grande" :href="photo(detail.photo_avant)" target="_blank" rel="noopener">
                                <img :src="photo(detail.photo_avant)" :alt="$t('projets.moments.avant') + ' : ' + detail.titre">
                                <span class="legende-photo">{{ $t('projets.moments.avant') }}</span>
                            </a>
                            <a class="photo-projet grande" :href="photo(detail.photo_apres)" target="_blank" rel="noopener">
                                <img :src="photo(detail.photo_apres)" :alt="$t('projets.moments.apres') + ' : ' + detail.titre">
                                <span v-if="detail.photo_avant !== detail.photo_apres" class="legende-photo">{{ $t('projets.moments.apres') }}</span>
                            </a>
                        </div>

                        <p v-if="detail.description" class="description-projet">{{ detail.description }}</p>

                        <div class="colonnes-projet">
                            <section>
                                <h3 class="titre-etapes">{{ $t('projets.etapes') }}</h3>
                                <p v-if="!detail.etapes.length" class="discret">{{ $t('projets.aucune_etape') }}</p>
                                <ol class="frise">
                                    <li v-for="(e, i) in detail.etapes" :key="e.id" class="etape-frise">
                                        <span class="numero-etape" aria-hidden="true">{{ i + 1 }}</span>
                                        <div v-if="e.photos.length" class="photos-etape" :class="'nb-' + e.photos.length">
                                            <a v-for="id in e.photos" :key="id" class="photo-projet" :href="photo(id)" target="_blank" rel="noopener">
                                                <img :src="photo(id)" :alt="e.titre" loading="lazy">
                                            </a>
                                        </div>
                                        <div class="texte-etape">
                                            <span class="moment" :class="'moment-' + e.moment">{{ $t('projets.moments.' + e.moment) }}</span>
                                            <h4>{{ e.titre || $t('projets.etape_n', { n: i + 1 }) }}</h4>
                                            <p v-if="e.description">{{ e.description }}</p>
                                            <span class="discret">{{ dateLongue(e.date) }}</span>
                                        </div>
                                    </li>
                                </ol>
                            </section>

                            <div class="cote-projet">
                                <div class="bloc-cote">
                                    <span class="titre-bloc">{{ $t('galerie.auteur') }}</span>
                                    <span class="auteur-projet">
                                        <span class="initiales-auteur grand" :class="'role-' + groupeRole(detail.role_auteur)">{{ initiales(detail.auteur) }}</span>
                                        <span>
                                            <strong>{{ detail.auteur }}</strong>
                                            <span v-if="groupeRole(detail.role_auteur) === 'artisan'" class="badge-role">{{ $t('forums.roles.artisan') }}</span>
                                            <span class="discret ligne">{{ $t('forums.membre_depuis', { date: moisAnnee(detail.membre_depuis) }) }}</span>
                                            <span class="discret ligne">{{ $t('galerie.compte_projets', { n: detail.nb_projets_auteur }, detail.nb_projets_auteur) }}</span>
                                        </span>
                                    </span>
                                </div>
                                <div class="bloc-cote">
                                    <span class="titre-bloc">{{ $t('galerie.discuter.titre') }}</span>
                                    <span class="discret">{{ $t('galerie.discuter.texte') }}</span>
                                    <a class="bouton-vitrine bouton-contour-sombre" :href="lienForum">{{ $t('galerie.discuter.bouton') }}</a>
                                    <button type="button" class="bouton-vitrine bouton-contour-sombre" @click="copierLien">
                                        {{ lienCopie ? $t('galerie.lien_copie') : $t('galerie.copier_lien') }}
                                    </button>
                                </div>
                                <a v-if="detail.mien" class="bouton-vitrine bouton-plein" href="/espace/projets">{{ $t('galerie.modifier_mon_projet') }}</a>
                            </div>
                        </div>
                    </article>
                </template>

            </div>
        </main>

        <footer class="pied-vitrine">
            <div class="contenu pied-contenu">
                <div class="marque">
                    <img src="assets/img/LOGO-pa.png" alt="" class="marque-logo">
                    <span>UpcycleConnect</span>
                </div>
                <p>{{ $t('vitrine.pied.texte') }}</p>
                <p class="droits">© {{ annee }} UpcycleConnect · AlterNext</p>
            </div>
        </footer>

    </div>

    <script src="<?= ressource("assets/js/vitrine.js") ?>"></script>
    <script src="<?= ressource("assets/js/galerie-projets.js") ?>"></script>
</body>

</html>
