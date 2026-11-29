/**
 * @file Application Vue de la page « Annonces » (espace/annonces.php), pour les particuliers et
 * les professionnels, présentée comme un site de petites annonces.
 * Les filtres sont appliqués par l'API ; « Voir plus » ajoute la page suivante (24 annonces).
 * L'adresse /espace/annonces?annonce=12 ouvre directement la fiche d'une annonce (adresse partageable).
 * Les photos des annonces publiées sont publiques : `<img src>` pointe directement sur l'API.
 * Routes API appelées : GET /api/annonces (liste filtrée, ou « mes objets » avec mes_objets=true),
 * GET /api/annonces/{id}, POST /api/annonces/{id}/reserver, DELETE /api/annonces/{id}/reservation,
 * POST /api/commandes (achat, via demarrerAchat), GET /api/documents/{id}/pdf (facture),
 * GET /api/annonces/photos/{id}.
 */

/**
 * Requête média des grands écrans : la liste et la fiche y sont affichées côte à côte,
 * et la première annonce est ouverte d'office ; sur petit écran la fiche est une fenêtre plein écran.
 * @type {MediaQueryList}
 */
const GRAND_ECRAN_ANNONCES = window.matchMedia("(min-width: 1200px)");

/**
 * Matériaux proposés dans le filtre (clés de traduction et valeurs envoyées à l'API).
 * @type {Array<string>}
 */
const MATERIAUX_ANNONCES = ["bois", "metal", "textile", "verre", "plastique"];

/**
 * Crée un nouvel objet de filtres vides (tri par annonces les plus récentes).
 * Une fonction plutôt qu'une constante, pour obtenir un objet neuf à chaque réinitialisation.
 * @returns {Object} Les filtres de recherche.
 */
const filtresVides = () => ({ q: "", type: "", materiau: "", projet: "", lieu: "", prix_max: "", tri: "recentes" });

/**
 * Application Vue de la page, créée et montée sur #app par demarrerApp (api.js)
 * une fois le menu filtré selon le rôle et les traductions chargées.
 */
demarrerApp({
    /**
     * État de la page : liste et filtres, onglet actif (« toutes » ou « objets »),
     * fiche ouverte (`fiche`, null si aucune) et indicateurs de chargement et d'erreur.
     * @returns {Object}
     */
    data() {
        return {
            onglet: "toutes",
            annonces: [],
            objets: [],
            total: 0,
            page: 1,
            lieux: [],
            materiaux: MATERIAUX_ANNONCES,
            projets: PROJETS_POTENTIELS,
            filtres: filtresVides(),

            fiche: null,
            photoActive: 0,
            chargement: true,
            chargementSuite: false,
            envoi: false,
            erreur: "",
            erreurAction: "",
        };
    },

    computed: {
        /**
         * Annonces de l'onglet actif : toutes les annonces, ou les objets de l'utilisateur.
         * @returns {Array<Object>}
         */
        annoncesAffichees() {
            return this.onglet === "objets" ? this.objets : this.annonces;
        },

        /**
         * Indique si au moins un filtre est rempli (le tri ne compte pas), pour afficher « Effacer les filtres ».
         * @returns {boolean}
         */
        filtresActifs() {
            const f = this.filtres;
            return Boolean(f.q.trim() || f.type || f.materiau || f.projet || f.lieu || f.prix_max);
        },
    },

    /**
     * Prépare la recherche au fil de la frappe : filtrerPlusTard ne relance la recherche qu'après
     * une pause dans la saisie (differer, api.js), pour éviter une requête par touche.
     * @returns {void}
     */
    created() {
        this.filtrerPlusTard = differer(() => this.filtrer());
    },

    /**
     * Charge les annonces et les objets de l'utilisateur, ouvre la fiche demandée dans l'adresse
     * (ou la première annonce sur grand écran), et ferme la fiche avec Échap sur petit écran.
     * @async
     * @returns {Promise<void>}
     */
    async mounted() {
        await Promise.all([this.charger(), this.chargerObjets()]);
        this.chargement = false;

        // Fiche demandée dans l'adresse (lien d'une notification) ; un objet réservé, reçu ou acheté
        // s'ouvre dans l'onglet « Mes objets »
        const demandee = Number(new URLSearchParams(window.location.search).get("annonce"));
        if (demandee) {
            await this.ouvrir(demandee);
            if (this.fiche && this.fiche.etat_objet) {
                this.onglet = "objets";
            }
        } else if (GRAND_ECRAN_ANNONCES.matches && this.annonces.length) {
            this.ouvrir(this.annonces[0].id, false);
        }

        document.addEventListener("keydown", (evenement) => {
            if (evenement.key === "Escape" && this.fiche && !GRAND_ECRAN_ANNONCES.matches) {
                this.fermer();
            }
        });
    },

    /**
     * Méthodes de la page ; formaterDate et formaterPrix viennent de outils.js.
     */
    methods: {
        formaterDate,
        formaterPrix,

        /**
         * Construit les paramètres de recherche envoyés à GET /api/annonces (seuls les filtres remplis).
         * @param {number} page - Numéro de la page demandée.
         * @returns {URLSearchParams}
         */
        parametres(page) {
            const parametres = new URLSearchParams({ page, tri: this.filtres.tri });
            for (const cle of ["type", "materiau", "projet", "lieu", "prix_max"]) {
                if (this.filtres[cle]) {
                    parametres.set(cle, this.filtres[cle]);
                }
            }
            if (this.filtres.q.trim()) {
                parametres.set("q", this.filtres.q.trim());
            }
            return parametres;
        },

        /**
         * Charge la première page d'annonces, ou la page suivante si `suite` est vrai.
         * Chaque appel reçoit un numéro : si une requête plus récente a été lancée entre-temps,
         * la réponse en retard est ignorée, pour que la liste corresponde toujours aux derniers filtres.
         * @async
         * @param {boolean} [suite=false] - Ajouter la page suivante au lieu de remplacer la liste.
         * @returns {Promise<void>}
         */
        async charger(suite = false) {
            const numero = (this.numeroRequete = (this.numeroRequete || 0) + 1);
            const page = suite ? this.page + 1 : 1;
            try {
                const reponse = await appelerApi(`/annonces?${this.parametres(page)}`);
                if (numero !== this.numeroRequete) {
                    return;
                }
                if (!reponse.ok) {
                    throw new Error();
                }
                const liste = await reponse.json();
                this.annonces = suite ? [...this.annonces, ...liste.annonces] : liste.annonces;
                this.total = liste.total;
                this.page = page;
                this.lieux = liste.lieux;
                this.erreur = "";
            } catch (erreur) {
                this.erreur = t("annonces.erreur_chargement");
            }
        },

        /**
         * Charge « Mes objets » : dons réservés ou reçus et objets achetés par l'utilisateur.
         * @async
         * @returns {Promise<void>}
         */
        async chargerObjets() {
            const reponse = await appelerApi("/annonces?mes_objets=true");
            if (reponse.ok) {
                this.objets = await reponse.json();
            }
        },

        /**
         * Modifie un filtre (si une clé est donnée) puis recharge la liste.
         * @param {string} [cle] - Nom du filtre à modifier.
         * @param {string} [valeur] - Nouvelle valeur du filtre.
         * @returns {void}
         */
        filtrer(cle, valeur) {
            if (cle) {
                this.filtres[cle] = valeur;
            }
            this.charger();
        },

        /**
         * Remet tous les filtres à zéro et recharge la liste.
         * @returns {void}
         */
        effacerFiltres() {
            this.filtres = filtresVides();
            this.charger();
        },

        /**
         * Ajoute la page suivante d'annonces à la liste (bouton « Voir plus »).
         * @async
         * @returns {Promise<void>}
         */
        async voirPlus() {
            this.chargementSuite = true;
            await this.charger(true);
            this.chargementSuite = false;
        },

        /**
         * Change d'onglet ; sur grand écran, ouvre la première annonce de l'onglet, sinon ferme la fiche.
         * @param {string} onglet - « toutes » ou « objets ».
         * @returns {void}
         */
        changerOnglet(onglet) {
            this.onglet = onglet;
            const premiere = this.annoncesAffichees[0];
            if (GRAND_ECRAN_ANNONCES.matches && premiere) {
                this.ouvrir(premiere.id, false);
            } else {
                this.fermer();
            }
        },

        /**
         * Ouvre la fiche détaillée d'une annonce (photos, vendeur, réservation) et place le défilement
         * en haut de la fiche (grand écran) ou le focus sur le bouton de fermeture (petit écran).
         * @async
         * @param {number} id - Identifiant de l'annonce.
         * @param {boolean} [mettreAJourAdresse=true] - Écrire ?annonce=id dans l'adresse, sans recharger la page.
         * @returns {Promise<void>}
         */
        async ouvrir(id, mettreAJourAdresse = true) {
            this.erreurAction = "";
            try {
                const reponse = await appelerApi(`/annonces/${id}`);
                if (!reponse.ok) {
                    throw new Error(await messageErreur(reponse));
                }
                this.fiche = await reponse.json();
                this.photoActive = 0;
                if (mettreAJourAdresse) {
                    history.replaceState(null, "", `?annonce=${id}`);
                }
                this.$nextTick(() => {
                    const fiche = document.querySelector(".fiche-annonce");
                    if (fiche && GRAND_ECRAN_ANNONCES.matches) {
                        fiche.scrollTop = 0;
                    } else if (fiche) {
                        fiche.querySelector(".fermer-fiche").focus();
                    }
                });
            } catch (erreur) {
                this.erreur = erreur.message || t("annonces.erreur_chargement");
            }
        },

        /**
         * Ferme la fiche et retire ?annonce= de l'adresse.
         * @returns {void}
         */
        fermer() {
            this.fiche = null;
            history.replaceState(null, "", window.location.pathname);
        },

        /**
         * Achète l'objet en vente : l'objet est réservé le temps du paiement, puis cédé à l'acheteur une fois payé.
         * En cas d'échec, le message est affiché et la liste rechargée (l'objet a pu être pris entre-temps).
         * @async
         * @returns {Promise<void>}
         */
        async acheter() {
            this.erreurAction = "";
            this.envoi = true;
            const erreur = await demarrerAchat("vente", this.fiche.id);
            if (erreur) {
                this.erreurAction = erreur;
                this.envoi = false;
                this.charger();
            }
        },

        /**
         * Réserve le don affiché dans la fiche.
         * @async
         * @returns {Promise<void>}
         */
        async reserver() {
            await this.action(`/annonces/${this.fiche.id}/reserver`, "POST");
        },

        /**
         * Annule la réservation du don affiché dans la fiche.
         * @async
         * @returns {Promise<void>}
         */
        async annulerReservation() {
            await this.action(`/annonces/${this.fiche.id}/reservation`, "DELETE");
        },

        /**
         * Envoie une action sur l'annonce ouverte, puis recharge les listes et la fiche pour afficher son nouvel état.
         * @async
         * @param {string} chemin - Route API de l'action.
         * @param {string} methode - Méthode HTTP (POST, DELETE).
         * @returns {Promise<void>}
         */
        async action(chemin, methode) {
            this.erreurAction = "";
            this.envoi = true;
            try {
                const reponse = await appelerApi(chemin, { method: methode });
                if (!reponse.ok) {
                    this.erreurAction = await messageErreur(reponse);
                    return;
                }
                const id = this.fiche.id;
                await Promise.all([this.charger(), this.chargerObjets()]);
                await this.ouvrir(id, false);
            } catch (erreur) {
                this.erreurAction = t("commun.serveur_injoignable");
            } finally {
                this.envoi = false;
            }
        },

        /**
         * Ouvre la facture PDF de l'achat dans un nouvel onglet (recupererPdf, api.js, car l'API exige le jeton).
         * @async
         * @returns {Promise<void>}
         */
        async voirFacture() {
            this.erreurAction = "";
            try {
                await recupererPdf(`/documents/${this.fiche.facture_id}/pdf`);
            } catch (erreur) {
                this.erreurAction = erreur.message;
            }
        },

        /**
         * Adresse publique d'une photo d'annonce.
         * @param {number} id - Identifiant de la photo.
         * @returns {string}
         */
        photo(id) {
            return `${API_BASE_URL}/annonces/photos/${id}`;
        },

        /**
         * Initiales (deux au plus) d'un nom, affichées dans l'avatar du vendeur.
         * @param {?string} nom - Nom complet.
         * @returns {string}
         */
        initiales(nom) {
            return (nom || "").split(/\s+/).filter(Boolean).slice(0, 2).map((mot) => mot[0].toUpperCase()).join("");
        },

        /**
         * Mois et année d'une date (ex. « membre depuis mars 2026 »).
         * @param {string} valeur - Date ISO 8601.
         * @returns {string}
         */
        moisAnnee(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { month: "long", year: "numeric" });
        },

        /**
         * Ancienneté relative d'une annonce : « aujourd'hui », « il y a 3 jours », « il y a 2 semaines »…
         * puis la date complète au-delà de 60 jours. Traduit dans la langue de l'utilisateur (Intl.RelativeTimeFormat).
         * @param {string} valeur - Date ISO 8601.
         * @returns {string}
         */
        ilYA(valeur) {
            const jours = Math.floor((Date.now() - new Date(valeur)) / 86400000);
            const format = new Intl.RelativeTimeFormat(langueCourante(), { numeric: "auto" });
            if (jours < 7) {
                return format.format(-jours, "day");
            }
            if (jours < 60) {
                return format.format(-Math.floor(jours / 7), "week");
            }
            return formaterDate(valeur);
        },
    },
});
