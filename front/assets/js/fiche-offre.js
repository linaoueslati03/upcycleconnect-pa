/**
 * @file Composant Vue <fiche-offre> : fenêtre de détail d'une formation, d'un atelier ou d'un événement,
 * commune à tous les espaces (enregistrée par demarrerApp dans api.js, chargée par inclus/entete.php).
 *
 * Utilisation : <fiche-offre :offre="ficheOuverte" @fermer="ficheOuverte = null"></fiche-offre>
 * La fenêtre est ouverte tant que « offre » n'est pas null. L'objet doit contenir le champ « type »
 * (formation, atelier ou evenement) ; les autres champs sont ceux renvoyés par l'API et ne sont affichés
 * que s'ils existent. Le contenu placé entre les balises (boutons d'action) s'affiche en bas de la fiche.
 * Pour le salarié qui anime l'offre et pour l'administrateur, la fiche affiche aussi la liste des inscrits
 * (GET /api/salaries/offres/{type}/{id}/inscrits) ; elle reste cachée si l'API refuse l'accès.
 */

/**
 * Charge une offre complète depuis l'API (GET /api/formations/{id}, /api/ateliers/{id} ou
 * /api/evenements/{id}), pour les pages dont la liste ne contient pas tous les détails (plannings).
 * @async
 * @param {string} type - formation, atelier ou evenement.
 * @param {number} id - Identifiant de l'offre.
 * @returns {Promise<?Object>} L'offre avec son champ « type », ou null si elle n'a pas pu être chargée.
 */
async function chargerOffre(type, id) {
    const reponse = await appelerApi(`/${type}s/${id}`);
    if (!reponse.ok) {
        return null;
    }
    const offre = await reponse.json();
    return { ...offre, type: type };
}

/**
 * Définition du composant. Il réutilise <fenetre-modale> pour la fenêtre (fermeture, clavier, défilement).
 * @type {Object}
 */
const FicheOffre = {
    /**
     * @property {?Object} offre - Offre à afficher, ou null quand la fenêtre est fermée.
     */
    props: {
        offre: { type: Object, default: null },
    },

    /** Événement « fermer » : le parent remet sa variable à null. */
    emits: ["fermer"],

    data() {
        return {
            /** @type {?Array<Object>} Inscrits de l'offre, ou null si la liste n'est pas visible. */
            inscrits: null,
        };
    },

    watch: {
        /** À chaque ouverture d'une fiche, recharge la liste des inscrits. */
        offre() {
            this.chargerInscrits();
        },
    },

    template: `
        <fenetre-modale :ouverte="offre !== null" :titre="offre ? offre.titre : ''" @fermer="$emit('fermer')">
            <div v-if="offre" class="fiche-offre">
                <p class="fiche-offre-badges">
                    <span class="badge-statut">{{ $t('offre.' + offre.type) }}</span>
                    <span v-if="offre.statut" class="badge-statut" :class="'statut-' + offre.statut">{{ $t('statut.' + offre.statut) }}</span>
                </p>

                <dl class="fiche-offre-details">
                    <dt>{{ $t('commun.date_debut') }}</dt>
                    <dd>{{ formaterDateHeure(offre.date_debut) }}</dd>

                    <template v-if="offre.date_fin">
                        <dt>{{ $t('commun.date_fin') }}</dt>
                        <dd>{{ formaterDateHeure(offre.date_fin) }}</dd>
                    </template>

                    <dt>{{ $t('commun.lieu') }}</dt>
                    <dd>{{ offre.lieu || $t('commun.non_precisee') }}<template v-if="offre.site"> ({{ offre.site }})</template></dd>

                    <template v-if="offre.type === 'formation'">
                        <dt>{{ $t('salaries.formations.places') }}</dt>
                        <dd>{{ offre.nb_places ?? '—' }}</dd>

                        <dt>{{ $t('commun.tarif') }}</dt>
                        <dd>{{ formaterTarif(offre.tarif) }}</dd>

                        <template v-if="offre.materiel_necessaire">
                            <dt>{{ $t('salaries.formations.materiel') }}</dt>
                            <dd>{{ offre.materiel_necessaire }}</dd>
                        </template>
                    </template>
                </dl>

                <h3>{{ $t('commun.description') }}</h3>
                <p class="fiche-offre-description">{{ offre.description || '—' }}</p>

                <p v-if="offre.statut === 'refuse' && offre.motif_refus" class="erreur">
                    {{ $t('fiche_offre.motif_refus') }} : {{ offre.motif_refus }}
                </p>

                <template v-if="inscrits">
                    <h3>{{ $t('fiche_offre.inscrits') }} ({{ inscrits.length }})</h3>
                    <p v-if="inscrits.length === 0" class="discret">{{ $t('fiche_offre.aucun_inscrit') }}</p>
                    <table v-else class="fiche-offre-inscrits">
                        <tr v-for="i in inscrits" :key="i.email">
                            <td>{{ i.prenom }} {{ i.nom }}</td>
                            <td>{{ i.email }}</td>
                            <td>{{ new Date(i.date_inscription).toLocaleDateString(langueCourante()) }}</td>
                        </tr>
                    </table>
                </template>

                <div class="form-buttons">
                    <slot></slot>
                </div>
            </div>
        </fenetre-modale>
    `,

    methods: {
        /**
         * Charge les inscrits de l'offre ouverte, seulement pour un salarié ou l'administrateur.
         * Si l'API refuse (salarié qui n'anime pas l'offre), la liste reste cachée.
         * @async
         */
        async chargerInscrits() {
            this.inscrits = null;
            const role = roleConnecte();
            if (!this.offre || (role !== "salarie" && role !== "administrateur")) {
                return;
            }
            const reponse = await appelerApi(`/salaries/offres/${this.offre.type}/${this.offre.id}/inscrits`);
            if (reponse.ok) {
                this.inscrits = await reponse.json();
            }
        },

        /**
         * Date et heure lisibles dans la langue de l'utilisateur (ex. « mardi 3 mars 2026 à 10:00 »).
         * @param {string} date - Date ISO 8601 renvoyée par l'API.
         * @returns {string}
         */
        formaterDateHeure(date) {
            return new Date(date).toLocaleString(langueCourante(), {
                weekday: "long", day: "numeric", month: "long", year: "numeric", hour: "2-digit", minute: "2-digit",
            });
        },

        /**
         * Tarif en euros, ou « Gratuit » s'il est nul ou absent.
         * @param {?number} tarif - Montant en euros.
         * @returns {string}
         */
        formaterTarif(tarif) {
            if (!tarif) {
                return this.$t("commun.gratuit");
            }
            return Number(tarif).toLocaleString(langueCourante(), { style: "currency", currency: "EUR" });
        },
    },
};
