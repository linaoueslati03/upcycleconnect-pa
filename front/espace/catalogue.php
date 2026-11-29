<?php
/**
 * Catalogue des formations, ateliers et événements, présenté comme un agenda.
 *
 * « À la une » (les prochaines formations), onglets À venir / Mes inscriptions / Passées, recherche et filtres,
 * sessions groupées par mois, et une fiche détaillée (à droite sur grand écran, en plein écran sinon).
 * L'inscription à une session payante passe par une commande (page paiement) ; les sessions passées donnent
 * accès à l'attestation.
 *
 * Rôles autorisés : particulier.
 * Le contrôle du rôle dans le navigateur vient de espace/inclus/espace.php ; l'API vérifie aussi le rôle.
 * Données : GET /api/catalogue, POST /api/inscriptions. Feuille de style supplémentaire : catalogue.css.
 *
 * @see js/catalogue.js
 */
require "inclus/espace.php";
$titrePage = "nav.catalogue";
$feuillesStyle[] = "../assets/css/catalogue.css";
?>
<!DOCTYPE html>
<html lang="fr">

<head>
    <?php include "../inclus/entete.php"; ?>
</head>

<body>
    <?php include "../inclus/navigation.php"; ?>

    <div id="app">
        <main class="catalogue">

            <div class="page-header">
                <h1>{{ $t('catalogue.titre') }}</h1>
            </div>
            <p class="intro-catalogue">{{ $t('catalogue.sous_titre') }}</p>

            <p v-if="erreur && !selection" class="erreur">{{ erreur }}</p>
            <p v-if="message" class="succes">{{ message }}</p>

            <!-- À la une : les 3 prochaines formations où il reste de la place -->
            <section v-if="aLaUne.length" class="a-la-une" :aria-label="$t('catalogue.a_la_une')">
                <button v-for="(o, i) in aLaUne" :key="cle(o)" type="button" class="carte-une"
                    :class="['teinte-' + i, { principale: i === 0 }]" @click="ouvrir(o)">
                    <span class="motif" aria-hidden="true"></span>
                    <span class="etiquette-une">{{ alerteUne(o) }}</span>
                    <span class="titre-une">{{ o.titre }}</span>
                    <span v-if="i === 0 && o.description" class="texte-une">{{ o.description }}</span>
                    <span class="bas-une">
                        <span>{{ dateCourte(o.date_debut) }}<template v-if="o.lieu"> · {{ o.lieu }}</template> · {{ prix(o) }}</span>
                        <span v-if="i === 0" class="bouton-une">{{ $t('catalogue.voir_detail') }}</span>
                    </span>
                </button>
            </section>

            <!-- Onglets -->
            <div class="onglets-catalogue" role="tablist">
                <button v-for="o in onglets" :key="o" type="button" role="tab" :aria-selected="onglet === o"
                    :class="{ actif: onglet === o }" @click="changerOnglet(o)">
                    {{ $t('catalogue.onglets.' + o) }}
                    <span v-if="o !== 'passees'" class="compte">{{ o === 'a_venir' ? offres.length : mesInscriptions.length }}</span>
                </button>
            </div>

            <!-- Recherche et filtres -->
            <div class="filtres-catalogue">
                <input id="recherche-catalogue" type="search" v-model="recherche"
                    :placeholder="$t('catalogue.rechercher')" :aria-label="$t('catalogue.rechercher')">
                <div class="etiquettes-filtres" role="group" :aria-label="$t('catalogue.filtrer')">
                    <button type="button" :class="{ actif: !typeFiltre }" @click="typeFiltre = ''">{{ $t('commun.tous') }}</button>
                    <button v-for="type in typesOffre" :key="type" type="button" :class="['filtre-' + type, { actif: typeFiltre === type }]"
                        @click="typeFiltre = typeFiltre === type ? '' : type">{{ $t('catalogue.types.' + type) }}</button>
                    <span class="separateur" aria-hidden="true"></span>
                    <button type="button" :class="{ actif: gratuitSeulement }" :aria-pressed="gratuitSeulement"
                        @click="gratuitSeulement = !gratuitSeulement">{{ $t('commun.gratuit') }}</button>
                    <button v-if="onglet !== 'passees'" type="button" :class="{ actif: placesSeulement }" :aria-pressed="placesSeulement"
                        @click="placesSeulement = !placesSeulement">{{ $t('catalogue.places_disponibles') }}</button>
                    <button v-if="onglet !== 'passees'" type="button" :class="{ actif: semaineSeulement }" :aria-pressed="semaineSeulement"
                        @click="semaineSeulement = !semaineSeulement">{{ $t('catalogue.cette_semaine') }}</button>
                    <select id="lieu-catalogue" v-model="lieuFiltre" :aria-label="$t('commun.lieu')">
                        <option value="">{{ $t('catalogue.tous_lieux') }}</option>
                        <option v-for="lieu in lieux" :key="lieu" :value="lieu">{{ lieu }}</option>
                    </select>
                </div>
            </div>

            <div class="mise-en-page-catalogue" :class="{ 'avec-fiche': selection }">

                <!-- Sessions groupées par mois -->
                <div class="agenda">
                    <p v-if="chargement" class="discret">{{ $t('commun.chargement') }}</p>
                    <div v-else-if="!sessionsFiltrees.length" class="vide-catalogue">
                        <p>{{ messageVide }}</p>
                        <button v-if="filtresActifs" type="button" class="button-draft" @click="effacerFiltres">{{ $t('catalogue.effacer_filtres') }}</button>
                    </div>

                    <template v-for="groupe in parMois" :key="groupe.cle">
                        <h2 class="mois">{{ groupe.titre }}</h2>
                        <ul class="sessions">
                            <li v-for="o in groupe.sessions" :key="cle(o)">
                                <button type="button" class="session" :class="['session-' + o.type, { inscrite: o.inscrit, choisie: estChoisie(o) }]"
                                    :aria-pressed="estChoisie(o)" @click="ouvrir(o)">
                                    <span class="pastille-date">
                                        <strong>{{ jour(o.date_debut) }}</strong>
                                        <span>{{ jourSemaine(o.date_debut) }}</span>
                                    </span>
                                    <span class="infos-session">
                                        <span class="type-offre" :class="'type-' + o.type">{{ $t('offre.' + o.type) }}</span>
                                        <span class="titre-session">{{ o.titre }}</span>
                                        <span class="discret">{{ horaire(o) }}<template v-if="o.lieu"> · {{ o.lieu }}</template> · {{ $t('catalogue.avec', { nom: o.animateur }) }}</span>
                                    </span>
                                    <span class="places-session">
                                        <template v-if="onglet === 'passees'">
                                            <span class="discret">{{ $t('catalogue.terminee') }}</span>
                                        </template>
                                        <template v-else-if="o.nb_places !== null">
                                            <span :class="['etat-places', etatPlaces(o)]">{{ textePlaces(o) }}</span>
                                            <span class="jauge" aria-hidden="true"><span :class="etatPlaces(o)" :style="{ width: remplissage(o) + '%' }"></span></span>
                                        </template>
                                        <span v-else class="discret">{{ $t('catalogue.entree_libre') }}</span>
                                    </span>
                                    <span class="action-session">
                                        <span class="prix-session" :class="{ gratuit: !o.tarif }">{{ prix(o) }}</span>
                                        <span v-if="onglet === 'passees'" class="etat-bouton">{{ $t('catalogue.voir_detail') }}</span>
                                        <span v-else-if="o.inscrit" class="etat-bouton inscrit">✓ {{ $t('catalogue.inscrit_court') }}</span>
                                        <span v-else-if="complet(o)" class="etat-bouton complet">{{ $t('catalogue.complet') }}</span>
                                        <span v-else class="etat-bouton">{{ $t('catalogue.sinscrire') }}</span>
                                    </span>
                                </button>
                            </li>
                        </ul>
                    </template>
                </div>

                <!-- Fiche détaillée -->
                <section v-if="selection" class="fiche-session" :aria-label="selection.titre">
                    <button type="button" class="fermer-fiche" :aria-label="$t('commun.fermer')" @click="fermer">×</button>
                    <span class="type-offre" :class="'type-' + selection.type">{{ $t('offre.' + selection.type) }}</span>
                    <h2>{{ selection.titre }}</h2>

                    <dl class="faits-session">
                        <dt>{{ $t('catalogue.fiche.quand') }}</dt>
                        <dd>{{ dateLongue(selection.date_debut) }}, {{ horaire(selection) }}</dd>
                        <template v-if="duree(selection)">
                            <dt>{{ $t('catalogue.fiche.duree') }}</dt>
                            <dd>{{ duree(selection) }}</dd>
                        </template>
                        <template v-if="selection.lieu">
                            <dt>{{ $t('catalogue.fiche.ou') }}</dt>
                            <dd>{{ selection.lieu }}</dd>
                        </template>
                        <dt>{{ $t('catalogue.fiche.prix') }}</dt>
                        <dd>{{ prix(selection) }}</dd>
                        <template v-if="selection.nb_places !== null">
                            <dt>{{ $t('catalogue.fiche.places') }}</dt>
                            <dd>{{ $t('catalogue.fiche.places_sur', { restantes: selection.places_restantes, total: selection.nb_places }) }}</dd>
                        </template>
                    </dl>

                    <p v-if="selection.description" class="description-session">{{ selection.description }}</p>

                    <div v-if="selection.materiel" class="materiel-session">
                        <strong>{{ $t('catalogue.fiche.a_apporter') }}</strong> {{ selection.materiel }}
                    </div>

                    <div class="animateur-session">
                        <span class="initiales-animateur" aria-hidden="true">{{ initiales(selection.animateur) }}</span>
                        <span>
                            <strong>{{ selection.animateur }}</strong>
                            <span class="discret">{{ $t('catalogue.fiche.animateur.' + selection.type) }}</span>
                        </span>
                    </div>

                    <!-- Action selon l'état de la session -->
                    <div class="action-fiche">
                        <p v-if="erreur" class="erreur">{{ erreur }}</p>
                        <template v-if="onglet === 'passees'">
                            <button v-if="selection.attestation_id" type="button" class="button-submit" @click="telechargerAttestation(selection)">
                                {{ $t('catalogue.fiche.attestation') }}
                            </button>
                            <p v-else class="discret">{{ $t('catalogue.fiche.sans_attestation') }}</p>
                        </template>
                        <template v-else-if="selection.inscrit">
                            <p class="succes">✓ {{ $t('catalogue.inscrit') }}</p>
                            <a class="button-draft" href="planning">{{ $t('catalogue.fiche.voir_planning') }}</a>
                        </template>
                        <button v-else-if="complet(selection)" type="button" class="button-submit" disabled>{{ $t('catalogue.complet') }}</button>
                        <button v-else-if="selection.tarif > 0" type="button" class="button-submit"
                            :disabled="achatEnCours === cle(selection)" @click="payerEtInscrire(selection)">
                            {{ $t('catalogue.payer_inscrire', { prix: prix(selection) }) }}
                        </button>
                        <button v-else type="button" class="button-submit" :disabled="envoi" @click="inscrire(selection)">
                            {{ $t('catalogue.sinscrire') }}
                        </button>
                    </div>
                </section>
            </div>

        </main>
    </div>

    <script src="<?= ressource("js/catalogue.js") ?>"></script>
</body>

</html>
