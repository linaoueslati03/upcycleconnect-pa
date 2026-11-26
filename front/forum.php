<?php require_once __DIR__ . "/inclus/ressource.php"; ?>
<!DOCTYPE html>
<html lang="fr">

<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title data-titre="forums.titre_page">UpcycleConnect</title>
    <link rel="preconnect" href="https://fonts.googleapis.com">
    <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
    <link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600&family=Merriweather:wght@400;700&family=Poppins:wght@500;600;700&display=swap">
    <!-- Drapeaux des langues : bibliothèque flag-icons (licence MIT) -->
    <link rel="stylesheet" href="https://cdnjs.cloudflare.com/ajax/libs/flag-icons/7.2.3/css/flag-icons.min.css">
    <link rel="stylesheet" href="<?= ressource("assets/css/style.css") ?>">
    <link rel="stylesheet" href="<?= ressource("assets/css/accueil.css") ?>">
    <link rel="stylesheet" href="<?= ressource("assets/css/forum.css") ?>">
    <script src="<?= ressource("assets/js/config.js") ?>"></script>
    <script src="https://unpkg.com/vue@3.5.13/dist/vue.global.prod.js"></script>
    <script src="https://unpkg.com/vue-i18n@11.4.12/dist/vue-i18n.global.prod.js"></script>
    <script src="<?= ressource("assets/js/api.js") ?>"></script>
    <script src="<?= ressource("assets/js/fenetre-modale.js") ?>"></script>
</head>

<!-- Forum public, sur le modèle d'un forum classique : index des catégories, tableau des sujets d'une catégorie,
     messages d'un sujet avec la carte de leur auteur. Tout le monde lit les sujets publics, seuls les inscrits
     connectés écrivent. Même page pour les visiteurs et les membres (l'entrée « Forums » des espaces y mène). -->
<body class="page-accueil page-forum">

    <div id="app">

        <header class="bandeau bandeau-forum">

            <div class="barre-haut">
                <nav class="liens-secondaires" :aria-label="$t('vitrine.nav.compte')">
                    <div class="choix-langue-vitrine" ref="choixLangue" @keydown.esc="menuLangue = false">
                        <button type="button" class="langue-actuelle" :aria-label="$t('commun.langue')"
                            aria-haspopup="true" :aria-expanded="menuLangue" @click="menuLangue = !menuLangue">
                            <span v-if="pays(langue)" :class="'fi fi-' + pays(langue)"></span>
                            <span>{{ langue.toUpperCase() }}</span>
                            <span class="chevron-langue" :class="{ ouvert: menuLangue }"></span>
                        </button>
                        <transition name="liste-langues">
                            <ul v-if="menuLangue" class="liste-langues">
                                <li v-for="l in langues" :key="l.code">
                                    <button type="button" :class="{ actif: l.code === langue }"
                                        :aria-current="l.code === langue" @click="choisirLangueVitrine(l.code)">
                                        <span v-if="pays(l.code)" :class="'fi fi-' + pays(l.code)"></span>
                                        <span v-else class="code-sans-drapeau">{{ l.code.toUpperCase() }}</span>
                                        <span>{{ l.libelle }}</span>
                                    </button>
                                </li>
                            </ul>
                        </transition>
                    </div>
                    <a v-if="espace" class="bouton-vitrine bouton-plein" :href="espace">{{ $t('vitrine.mon_espace') }}</a>
                    <template v-else>
                        <a class="bouton-vitrine bouton-contour" :href="lienConnexion">{{ $t('connexion.se_connecter') }}</a>
                        <a class="bouton-vitrine bouton-plein inscription-haut" :href="lienInscription">{{ $t('connexion.creer_compte') }}</a>
                    </template>
                </nav>
            </div>

            <div class="barre-principale">
                <div class="marque">
                    <img src="assets/img/LOGO-pa.png" alt="" class="marque-logo">
                    <span>UpcycleConnect</span>
                </div>
                <nav class="liens-principaux" :aria-label="$t('vitrine.nav.sections')">
                    <a href="/">{{ $t('vitrine.nav.accueil') }}</a>
                    <a href="/#annonces">{{ $t('vitrine.nav.annonces') }}</a>
                    <a href="/#agenda">{{ $t('vitrine.nav.agenda') }}</a>
                    <a href="/forum" class="actif" aria-current="page">{{ $t('vitrine.nav.forum') }}</a>
                </nav>
            </div>

            <div class="contenu titre-forum">
                <h1>{{ $t('forums.titre') }}</h1>
                <p>{{ $t('forums.sous_titre') }}</p>
            </div>
        </header>

        <main>
            <div class="contenu forum">

                <!-- Fil d'Ariane : Forum › Catégorie › Sujet -->
                <nav v-if="vue !== 'index'" class="fil-ariane" :aria-label="$t('forums.fil_ariane')">
                    <a href="/forum" @click.prevent="allerA({})">{{ $t('forums.index') }}</a>
                    <template v-if="categorieCourante">
                        <span aria-hidden="true">›</span>
                        <a v-if="vue === 'sujet'" :href="'/forum?categorie=' + categorieCourante"
                            @click.prevent="allerA({ categorie: categorieCourante })">{{ nomCategorie(categorieCourante) }}</a>
                        <span v-else aria-current="page">{{ nomCategorie(categorieCourante) }}</span>
                    </template>
                    <template v-else-if="vue === 'liste'">
                        <span aria-hidden="true">›</span>
                        <span aria-current="page">{{ $t('forums.resultats', { q: recherche.trim() }) }}</span>
                    </template>
                    <template v-if="vue === 'sujet' && detail">
                        <span aria-hidden="true">›</span>
                        <span aria-current="page">{{ detail.sujet.titre }}</span>
                    </template>
                </nav>

                <div v-if="vue === 'liste' && categorie" class="entete-categorie">
                    <h2>{{ nomCategorie(categorie) }}</h2>
                    <p>{{ $t('forums.categories.' + categorie + '.description') }}</p>
                </div>

                <!-- Barre d'outils (index et listes) -->
                <div v-if="vue !== 'sujet'" class="barre-forum">
                    <input id="recherche-forum" type="search" v-model="recherche" @input="rechercherPlusTard"
                        :placeholder="categorie ? $t('forums.rechercher_categorie') : $t('forums.rechercher')"
                        :aria-label="$t('forums.rechercher')">
                    <div v-if="vue === 'liste'" class="tris" role="group" :aria-label="$t('forums.trier')">
                        <button v-for="option in ['recents', 'actifs']" :key="option" type="button" class="tri"
                            :class="{ actif: tri === option }" :aria-pressed="tri === option" @click="trier(option)">
                            {{ $t('forums.tri.' + option) }}
                        </button>
                    </div>
                    <button v-if="connecte" type="button" class="bouton-vitrine bouton-plein" @click="ouvrirNouveauSujet">
                        + {{ $t('forums.nouveau') }}
                    </button>
                </div>

                <p v-if="message" class="succes">{{ message }}</p>
                <p v-if="chargement" class="message-vitrine">{{ $t('commun.chargement') }}</p>
                <p v-else-if="erreurChargement" class="message-vitrine">{{ $t('forums.erreur_chargement') }}</p>

                <!-- 1. Index : les catégories -->
                <template v-else-if="vue === 'index' && index">
                    <div class="tableau-forum-conteneur">
                        <table class="tableau-forum">
                            <thead>
                                <tr>
                                    <th>{{ $t('forums.colonnes.categorie') }}</th>
                                    <th class="col-n">{{ $t('forums.colonnes.sujets') }}</th>
                                    <th class="col-n">{{ $t('forums.colonnes.messages') }}</th>
                                    <th class="col-dernier">{{ $t('forums.colonnes.dernier_message') }}</th>
                                </tr>
                            </thead>
                            <tbody>
                                <tr v-for="c in index.categories" :key="c.code">
                                    <td>
                                        <a class="nom-categorie" :href="'/forum?categorie=' + c.code"
                                            @click.prevent="allerA({ categorie: c.code })">{{ nomCategorie(c.code) }}</a>
                                        <span class="description">{{ $t('forums.categories.' + c.code + '.description') }}</span>
                                        <span class="meta-mobile">{{ $t('forums.compte_sujets', { n: c.nb_sujets }, c.nb_sujets) }} · {{ $t('forums.compte_messages', { n: c.nb_messages }, c.nb_messages) }}</span>
                                    </td>
                                    <td class="col-n">{{ nombre(c.nb_sujets) }}</td>
                                    <td class="col-n">{{ nombre(c.nb_messages) }}</td>
                                    <td class="col-dernier">
                                        <template v-if="c.dernier_sujet_id">
                                            <a class="titre-dernier" :href="'/forum?sujet=' + c.dernier_sujet_id"
                                                @click.prevent="allerA({ sujet: c.dernier_sujet_id })">{{ c.dernier_titre }}</a>
                                            <span>{{ $t('forums.par_le', { auteur: c.dernier_auteur, date: dateCourte(c.dernier_le) }) }}</span>
                                        </template>
                                        <span v-else class="discret">{{ $t('forums.aucun_message') }}</span>
                                    </td>
                                </tr>
                            </tbody>
                        </table>
                    </div>

                    <div v-if="!connecte && index.reserves_membres > 0" class="sujets-reserves">
                        <span>{{ $t('forums.reserves', { n: index.reserves_membres }, index.reserves_membres) }}</span>
                        <a class="bouton-vitrine bouton-contour-sombre" :href="lienConnexion">{{ $t('forums.se_connecter_pour_lire') }}</a>
                    </div>

                    <p class="statistiques-forum">
                        {{ $t('forums.statistiques', { sujets: nombre(index.nb_sujets), messages: nombre(index.nb_messages), membres: nombre(index.nb_membres) }) }}
                        <template v-if="index.dernier_membre"> · {{ $t('forums.dernier_membre', { nom: index.dernier_membre }) }}</template>
                    </p>
                </template>

                <!-- 2. Une catégorie ou une recherche : le tableau des sujets -->
                <template v-else-if="vue === 'liste'">
                    <p v-if="!liste.sujets.length" class="message-vitrine">
                        {{ recherche.trim() ? $t('forums.aucun_resultat') : $t('forums.aucun') }}
                    </p>

                    <div v-else class="tableau-forum-conteneur">
                        <table class="tableau-forum">
                            <thead>
                                <tr>
                                    <th>{{ $t('forums.colonnes.sujet') }}</th>
                                    <th class="col-n">{{ $t('forums.colonnes.reponses') }}</th>
                                    <th class="col-n">{{ $t('forums.colonnes.vues') }}</th>
                                    <th class="col-dernier">{{ $t('forums.colonnes.dernier_message') }}</th>
                                </tr>
                            </thead>
                            <tbody>
                                <tr v-for="s in liste.sujets" :key="s.id" :class="{ 'ligne-epinglee': s.epingle }">
                                    <td>
                                        <span class="etiquettes">
                                            <span v-if="s.epingle" class="etiquette etiquette-epingle">{{ $t('forums.epingle') }}</span>
                                            <span v-if="s.visibilite === 'membres'" class="etiquette">{{ $t('forums.visibilite.membres.etiquette') }}</span>
                                            <span v-if="s.statut === 'en_attente'" class="etiquette etiquette-attente">{{ $t('forums.en_attente') }}</span>
                                        </span>
                                        <a class="titre-sujet" :href="'/forum?sujet=' + s.id" @click.prevent="allerA({ sujet: s.id })">{{ s.titre }}</a>
                                        <span class="description">
                                            {{ s.mien ? $t('forums.vous') : $t('forums.par', { auteur: s.auteur }) }}, {{ dateCourte(s.created_at) }}
                                            <template v-if="!categorie"> · {{ nomCategorie(s.categorie) }}</template>
                                        </span>
                                        <span class="meta-mobile">{{ $t('forums.compte_reponses', { n: s.nb_reponses }, s.nb_reponses) }} · {{ $t('forums.par_le', { auteur: s.dernier_auteur, date: dateCourte(s.dernier_message) }) }}</span>
                                    </td>
                                    <td class="col-n">{{ nombre(s.nb_reponses) }}</td>
                                    <td class="col-n">{{ nombre(s.nb_vues) }}</td>
                                    <td class="col-dernier">
                                        <span>{{ $t('forums.par', { auteur: s.dernier_auteur }) }}</span>
                                        <span class="discret">{{ dateHeure(s.dernier_message) }}</span>
                                    </td>
                                </tr>
                            </tbody>
                        </table>
                    </div>

                    <nav v-if="nombrePages > 1" class="pagination-forum" :aria-label="$t('forums.pages')">
                        <button type="button" class="bouton-vitrine bouton-contour-sombre" :disabled="liste.page <= 1"
                            @click="changerPage(liste.page - 1)">{{ $t('commun.precedent') }}</button>
                        <span>{{ $t('forums.page', { page: liste.page, total: nombrePages }) }}</span>
                        <button type="button" class="bouton-vitrine bouton-contour-sombre" :disabled="liste.page >= nombrePages"
                            @click="changerPage(liste.page + 1)">{{ $t('commun.suivant') }}</button>
                    </nav>

                    <div v-if="!connecte && liste.reserves_membres > 0" class="sujets-reserves">
                        <span>{{ $t('forums.reserves', { n: liste.reserves_membres }, liste.reserves_membres) }}</span>
                        <a class="bouton-vitrine bouton-contour-sombre" :href="lienConnexion">{{ $t('forums.se_connecter_pour_lire') }}</a>
                    </div>
                </template>

                <!-- 3. Un sujet : messages avec la carte de leur auteur -->
                <template v-else-if="vue === 'sujet'">
                    <div v-if="etatSujet === 'reserve'" class="encadre-forum">
                        <div>
                            <strong>{{ $t('forums.reserve.titre') }}</strong>
                            <p>{{ $t('forums.reserve.texte') }}</p>
                        </div>
                        <div class="actions-encadre">
                            <a class="bouton-vitrine bouton-contour-sombre" :href="lienConnexion">{{ $t('connexion.se_connecter') }}</a>
                            <a class="bouton-vitrine bouton-plein" :href="lienInscription">{{ $t('connexion.creer_compte') }}</a>
                        </div>
                    </div>

                    <p v-else-if="etatSujet === 'introuvable'" class="message-vitrine">{{ $t('forums.introuvable') }}</p>

                    <article v-else-if="detail" class="sujet-forum">
                        <header>
                            <h2>{{ detail.sujet.titre }}</h2>
                            <span class="etiquettes">
                                <span v-if="detail.sujet.epingle" class="etiquette etiquette-epingle">{{ $t('forums.epingle') }}</span>
                                <span class="etiquette">{{ $t('forums.visibilite.' + detail.sujet.visibilite + '.etiquette') }}</span>
                                <span v-if="detail.sujet.statut === 'en_attente'" class="etiquette etiquette-attente">{{ $t('forums.en_attente') }}</span>
                            </span>
                            <span class="discret">{{ $t('forums.compte_reponses', { n: detail.sujet.nb_reponses }, detail.sujet.nb_reponses) }} · {{ $t('forums.compte_vues', { n: detail.sujet.nb_vues }, detail.sujet.nb_vues) }}</span>
                        </header>

                        <p v-if="detail.sujet.statut === 'en_attente'" class="note-attente">{{ $t('forums.en_attente_texte') }}</p>

                        <ol class="messages-forum">
                            <li v-for="(m, position) in detail.messages" :key="m.id" :id="'message-' + m.id" class="message-forum">
                                <div class="carte-auteur">
                                    <span class="initiales" :class="'initiales-' + groupeRole(m.role)" aria-hidden="true">{{ initiales(m.auteur) }}</span>
                                    <strong class="nom-auteur">{{ m.auteur }}</strong>
                                    <span class="role-auteur" :class="'role-' + groupeRole(m.role)">{{ $t('forums.roles.' + groupeRole(m.role)) }}</span>
                                    <span>{{ $t('forums.membre_depuis', { date: moisAnnee(m.membre_depuis) }) }}</span>
                                    <span>{{ $t('forums.compte_messages', { n: m.nb_messages }, m.nb_messages) }}</span>
                                </div>
                                <div class="corps-message">
                                    <div class="entete-message">
                                        <span>{{ dateHeure(m.created_at) }}</span>
                                        <a :href="'#message-' + m.id" class="numero-message">#{{ position + 1 }}</a>
                                    </div>
                                    <template v-for="(bloc, i) in blocs(m.contenu)" :key="i">
                                        <blockquote v-if="bloc.citation">{{ bloc.texte }}</blockquote>
                                        <p v-else>{{ bloc.texte }}</p>
                                    </template>
                                    <div v-if="connecte" class="actions-message">
                                        <button v-if="detail.peut_repondre" type="button" @click="citer(m)">{{ $t('forums.citer') }}</button>
                                        <button v-if="!m.mien" type="button" class="signaler" @click="ouvrirSignalement(m.id)">{{ $t('forums.signaler') }}</button>
                                    </div>
                                </div>
                            </li>
                        </ol>

                        <form v-if="detail.peut_repondre" class="reponse-forum" @submit.prevent="repondre">
                            <label for="reponse-forum">{{ $t('forums.votre_reponse') }}</label>
                            <textarea id="reponse-forum" ref="reponse" v-model="reponse" maxlength="5000" required></textarea>
                            <p class="discret">{{ $t('forums.aide_citation') }}</p>
                            <p v-if="erreur" class="erreur">{{ erreur }}</p>
                            <div>
                                <button type="submit" class="bouton-vitrine bouton-plein" :disabled="envoi">{{ $t('forums.envoyer') }}</button>
                            </div>
                        </form>
                    </article>
                </template>

                <!-- Visiteur : invitation à rejoindre la communauté -->
                <div v-if="!connecte && !chargement && etatSujet !== 'reserve'" class="encadre-forum">
                    <div>
                        <strong>{{ $t('forums.rejoindre.titre') }}</strong>
                        <p>{{ $t('forums.rejoindre.texte') }}</p>
                    </div>
                    <div class="actions-encadre">
                        <a class="bouton-vitrine bouton-contour-sombre" :href="lienConnexion">{{ $t('connexion.se_connecter') }}</a>
                        <a class="bouton-vitrine bouton-plein" :href="lienInscription">{{ $t('connexion.creer_compte') }}</a>
                    </div>
                </div>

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

        <fenetre-modale :ouverte="nouveauSujetOuvert" :titre="$t('forums.nouveau')" @fermer="nouveauSujetOuvert = false">
            <form @submit.prevent="creerSujet">
                <div class="form-group">
                    <label for="categorie-sujet">{{ $t('forums.colonnes.categorie') }}</label>
                    <select id="categorie-sujet" v-model="nouveauSujet.categorie" required>
                        <option value="" disabled>{{ $t('forums.choisir_categorie') }}</option>
                        <option v-for="code in codesCategories" :key="code" :value="code">{{ nomCategorie(code) }}</option>
                    </select>
                </div>
                <div class="form-group">
                    <label for="titre-sujet">{{ $t('commun.titre') }}</label>
                    <input id="titre-sujet" type="text" v-model="nouveauSujet.titre" maxlength="150" required>
                </div>
                <div class="form-group">
                    <label for="contenu-sujet">{{ $t('forums.message') }}</label>
                    <textarea id="contenu-sujet" v-model="nouveauSujet.contenu" maxlength="5000" required></textarea>
                </div>
                <fieldset class="choix-visibilite">
                    <legend>{{ $t('forums.visibilite.question') }}</legend>
                    <label v-for="option in ['public', 'membres']" :key="option" :class="{ choisi: nouveauSujet.visibilite === option }">
                        <input type="radio" name="visibilite" :value="option" v-model="nouveauSujet.visibilite">
                        <span>
                            <strong>{{ $t('forums.visibilite.' + option + '.titre') }}</strong>
                            <span class="discret">{{ $t('forums.visibilite.' + option + '.texte') }}</span>
                        </span>
                    </label>
                </fieldset>
                <p v-if="!moderateur" class="discret">{{ $t('forums.validation_info') }}</p>
                <p v-if="erreur" class="erreur">{{ erreur }}</p>
                <div class="form-buttons">
                    <button type="submit" class="button-submit" :disabled="envoi">{{ $t('commun.publier') }}</button>
                    <button type="button" class="button-draft" @click="nouveauSujetOuvert = false">{{ $t('commun.annuler') }}</button>
                </div>
            </form>
        </fenetre-modale>

        <fenetre-modale :ouverte="signalementOuvert" :titre="$t('forums.signaler')" @fermer="signalementOuvert = false">
            <form @submit.prevent="signaler">
                <div class="form-group">
                    <label for="motif-signalement">{{ $t('forums.motif') }}</label>
                    <input id="motif-signalement" type="text" v-model="motif" maxlength="500" required>
                </div>
                <p v-if="erreur" class="erreur">{{ erreur }}</p>
                <div class="form-buttons">
                    <button type="submit" class="button-submit" :disabled="envoi">{{ $t('forums.envoyer_signalement') }}</button>
                    <button type="button" class="button-draft" @click="signalementOuvert = false">{{ $t('commun.annuler') }}</button>
                </div>
            </form>
        </fenetre-modale>

    </div>

    <script src="<?= ressource("assets/js/vitrine.js") ?>"></script>
    <script src="<?= ressource("assets/js/forum.js") ?>"></script>
</body>

</html>
