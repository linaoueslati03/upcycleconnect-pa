<?php
/**
 * En-tête des pages publiques secondaires (forum, projets).
 *
 * Contient le choix de la langue, les boutons de connexion, les liens vers l'accueil et entre les pages,
 * et le titre de la page. La page définit $pagePublique ("forum" ou "projets"), $titrePublic et
 * $sousTitrePublic (clés de traduction), et son application Vue fournit lienConnexion et lienInscription.
 * Le choix de la langue et le lien « Mon espace » viennent de la partie commune assets/js/vitrine.js.
 * Ouvert à tous.
 *
 * @see assets/js/vitrine.js
 */
?>
<header class="bandeau bandeau-court">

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
<?php foreach (["forum" => "vitrine.nav.forum", "projets" => "vitrine.nav.projets"] as $page => $cle): ?>
            <a href="/<?= $page ?>"<?= $page === $pagePublique ? ' class="actif" aria-current="page"' : "" ?>>{{ $t('<?= $cle ?>') }}</a>
<?php endforeach; ?>
        </nav>
    </div>

    <div class="contenu titre-page-publique">
        <h1>{{ $t('<?= $titrePublic ?>') }}</h1>
        <p>{{ $t('<?= $sousTitrePublic ?>') }}</p>
    </div>
</header>
