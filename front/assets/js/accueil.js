// Page d'accueil publique : chiffres, dernières annonces, prochains rendez-vous et dernières discussions
// publiques du forum (GET /api/accueil). Langue et connexion : partie commune des pages publiques (vitrine.js).

demarrerApp({
    mixins: [vitrine],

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
        // « Voir toutes les annonces » : la page Annonces si le rôle y a accès, sinon son espace ou la connexion
        lienAnnonces() {
            if (["particulier", "professionnel"].includes(this.role)) {
                return "/espace/annonces";
            }
            return this.espace || PAGE_CONNEXION;
        },
        lienCatalogue() {
            if (this.role === "particulier") {
                return "/espace/catalogue";
            }
            return this.espace || PAGE_CONNEXION;
        },
    },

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
        nombre(valeur) {
            return Number(valeur).toLocaleString(langueCourante());
        },

        prix(annonce) {
            if (annonce.type === "don" || !annonce.prix) {
                return t("commun.gratuit");
            }
            return Number(annonce.prix).toLocaleString(langueCourante(), { style: "currency", currency: "EUR" });
        },

        categorie(annonce) {
            if (!annonce.categorie_code) {
                return t("commun.non_precisee");
            }
            return t("categorie." + annonce.categorie_code, annonce.categorie_libelle || annonce.categorie_code);
        },

        date(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { day: "numeric", month: "long", year: "numeric" });
        },

        jour(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { day: "2-digit" });
        },

        mois(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { month: "short" });
        },

        photoAnnonce(id) {
            return `${API_BASE_URL}/annonces/photos/${id}`;
        },

        photoProjet(id) {
            return `${API_BASE_URL}/projets/photos/${id}`;
        },

        // Nombre de réponses d'une discussion du forum (« 1 réponse », « 3 réponses »)
        reponses(nombre) {
            return t("forums.compte_reponses", { n: nombre }, nombre);
        },

        heure(valeur) {
            return new Date(valeur).toLocaleString(langueCourante(), {
                weekday: "long", hour: "2-digit", minute: "2-digit",
            });
        },
    },
});
