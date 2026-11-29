/**
 * @file Page d'accueil publique (index.php) : chiffres, dernières annonces, prochains rendez-vous, projets et
 * dernières discussions publiques du forum, tout fourni par GET /api/accueil.
 * Langue et connexion : partie commune des pages publiques (mixin vitrine.js).
 */

demarrerApp({
    mixins: [vitrine],

    /**
     * @returns {Object} Données de l'accueil (null avant chargement), états de chargement et d'erreur,
     * clés des chiffres affichés et profils proposés à l'inscription.
     */
    data() {
        return {
            donnees: null,
            chargement: true,
            erreur: false,
            clesChiffres: ["membres", "objets_recuperes", "annonces_en_ligne", "rendez_vous_a_venir"],
            profils: ["particulier", "professionnel"],
        };
    },

    computed: {
        /**
         * Lien « Voir toutes les annonces » : la page Annonces si le rôle y a accès (particulier, professionnel),
         * sinon son espace ou la connexion.
         * @returns {string}
         */
        lienAnnonces() {
            if (["particulier", "professionnel"].includes(this.role)) {
                return "/espace/annonces";
            }
            return this.espace || PAGE_CONNEXION;
        },
        /**
         * Lien « Voir tout » de l'agenda : le catalogue (réservé aux particuliers), sinon l'espace ou la connexion.
         * @returns {string}
         */
        lienCatalogue() {
            if (this.role === "particulier") {
                return "/espace/catalogue";
            }
            return this.espace || PAGE_CONNEXION;
        },
    },

    /**
     * Charge le contenu de l'accueil (GET /api/accueil, route publique). En cas d'échec, un message remplace les blocs.
     * @async
     */
    async mounted() {
        try {
            const reponse = await appelerApi("/accueil");
            if (!reponse.ok) {
                throw new Error();
            }
            this.donnees = await reponse.json();
        } catch (erreur) {
            this.erreur = true;
        }
        this.chargement = false;
    },

    methods: {
        /**
         * Formate un nombre selon la langue affichée (séparateur de milliers).
         * @param {number|string} valeur
         * @returns {string}
         */
        nombre(valeur) {
            return Number(valeur).toLocaleString(langueCourante());
        },

        /**
         * Prix d'une annonce en euros, ou « Gratuit » pour un don ou une annonce sans prix.
         * @param {Object} annonce
         * @returns {string}
         */
        prix(annonce) {
            if (annonce.type === "don" || !annonce.prix) {
                return t("commun.gratuit");
            }
            return Number(annonce.prix).toLocaleString(langueCourante(), { style: "currency", currency: "EUR" });
        },

        /**
         * Nom traduit de la catégorie d'une annonce ; à défaut de traduction, le libellé enregistré en base.
         * @param {Object} annonce
         * @returns {string}
         */
        categorie(annonce) {
            if (!annonce.categorie_code) {
                return t("commun.non_precisee");
            }
            return t("categorie." + annonce.categorie_code, annonce.categorie_libelle || annonce.categorie_code);
        },

        /**
         * Date complète (ex. « 12 novembre 2026 ») dans la langue affichée.
         * @param {string} valeur - Date au format ISO.
         * @returns {string}
         */
        date(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { day: "numeric", month: "long", year: "numeric" });
        },

        /**
         * Jour du mois sur deux chiffres, pour la pastille de date d'un rendez-vous.
         * @param {string} valeur - Date au format ISO.
         * @returns {string}
         */
        jour(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { day: "2-digit" });
        },

        /**
         * Mois abrégé, pour la pastille de date d'un rendez-vous.
         * @param {string} valeur - Date au format ISO.
         * @returns {string}
         */
        mois(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { month: "short" });
        },

        /**
         * Adresse d'une photo d'annonce (GET /api/annonces/photos/{id}, route publique).
         * @param {number} id - Identifiant de la photo (champ « photo » de l'annonce).
         * @returns {string}
         */
        photoAnnonce(id) {
            return `${API_BASE_URL}/annonces/photos/${id}`;
        },

        /**
         * Adresse d'une photo de projet (GET /api/projets/photos/{id}, route publique).
         * @param {number} id - Identifiant de la photo (ex. photo « après » du projet).
         * @returns {string}
         */
        photoProjet(id) {
            return `${API_BASE_URL}/projets/photos/${id}`;
        },

        /**
         * Nombre de réponses d'une discussion du forum, avec le pluriel de la langue (« 1 réponse », « 3 réponses »).
         * @param {number} nombre
         * @returns {string}
         */
        reponses(nombre) {
            return t("forums.compte_reponses", { n: nombre }, nombre);
        },

        /**
         * Jour de la semaine et heure (ex. « mardi 14:00 ») d'un rendez-vous.
         * @param {string} valeur - Date au format ISO.
         * @returns {string}
         */
        heure(valeur) {
            return new Date(valeur).toLocaleString(langueCourante(), {
                weekday: "long", hour: "2-digit", minute: "2-digit",
            });
        },
    },
});
