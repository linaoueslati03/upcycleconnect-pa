/**
 * @file Back-office des documents, page admin/documents.php (réservée aux administrateurs) :
 * PDF archivés (contrats, attestations, fiches…) et codes de dépôt des conteneurs.
 * Les PDF sont générés et archivés par l'API (table documents) ; cette page permet de les retrouver,
 * de les ouvrir, de les télécharger et de créer un contrat ou un document administratif.
 *
 * Routes API appelées :
 * - GET /api/admin/documents et GET /api/admin/codes : listes filtrées et paginées ;
 * - GET /api/documents/{id}/pdf : ouverture ou téléchargement d'un PDF (avec le jeton) ;
 * - GET /api/utilisateurs?recherche=… : recherche du bénéficiaire d'un nouveau document ;
 * - POST /api/admin/documents : création d'un document administratif.
 */

/**
 * Onglets de la page ; l'onglet actif est repris de l'adresse (?onglet=…).
 *
 * @type {Array<string>}
 */
const ONGLETS_DOCUMENTS = ["documents", "codes"];
/**
 * Statuts proposés dans le filtre des codes de dépôt.
 *
 * @type {Array<string>}
 */
const STATUTS_CODES = ["validee", "deposee", "recuperee"];
/**
 * Crée un formulaire de document vide (une nouvelle copie à chaque appel).
 *
 * @returns {{type_document: string, titre: string, contenu: string}}
 */
const formulaireVide = () => ({ type_document: "contrat", titre: "", contenu: "" });

demarrerApp({
    /**
     * État de la page : onglet actif, filtres et résultats paginés des deux onglets, compteurs
     * de requêtes (pour ignorer les réponses arrivées en retard), messages, et état du formulaire
     * de création (bénéficiaire choisi, recherche et propositions).
     *
     * @returns {Object} État réactif initial.
     */
    data() {
        return {
            onglets: ONGLETS_DOCUMENTS,
            onglet: "documents",
            filtresDocuments: { recherche: "", type: "", page: 1 },
            documents: { documents: [], par_type: [], total: 0, par_page: 20 },
            filtresCodes: { recherche: "", statut: "", page: 1 },
            codes: { codes: [], total: 0, par_page: 20 },
            statutsCodes: STATUTS_CODES,
            chargement: false,
            numeroRequete: 0,
            erreur: "",
            succes: "",
            formulaireOuvert: false,
            formulaire: formulaireVide(),
            beneficiaire: null,
            rechercheBeneficiaire: "",
            propositions: [],
            rechercheEnCours: false,
            numeroRechercheBeneficiaire: 0,
            erreurFormulaire: "",
            enregistrement: false,
        };
    },

    computed: {
        /**
         * Nombre total de documents, tous types confondus (somme des compteurs par type).
         *
         * @returns {number}
         */
        totalTousTypes() {
            return this.documents.par_type.reduce((total, c) => total + c.nombre, 0);
        },
        /**
         * Nombre de pages de documents (au moins une).
         *
         * @returns {number}
         */
        pagesDocuments() {
            return Math.max(1, Math.ceil(this.documents.total / this.documents.par_page));
        },
        /**
         * Nombre de pages de codes de dépôt (au moins une).
         *
         * @returns {number}
         */
        pagesCodes() {
            return Math.max(1, Math.ceil(this.codes.total / this.codes.par_page));
        },
    },

    /**
     * Observateurs : une nouvelle recherche ou un nouveau filtre revient à la page 1 et relance
     * le chargement. Les recherches au clavier passent par les versions différées (créées dans
     * created) pour ne pas envoyer une requête à chaque touche.
     */
    watch: {
        "filtresDocuments.recherche"() {
            this.filtresDocuments.page = 1;
            this.chargerDocumentsEnDirect();
        },
        "filtresCodes.recherche"() {
            this.filtresCodes.page = 1;
            this.chargerCodesEnDirect();
        },
        "filtresCodes.statut"() {
            this.filtresCodes.page = 1;
            this.chargerCodes();
        },
        rechercheBeneficiaire() {
            this.chercherBeneficiaireEnDirect();
        },
    },

    /**
     * Crée les versions différées des chargements (300 ms par défaut, 250 ms pour le bénéficiaire).
     * Elles sont attachées à l'instance sans être réactives.
     */
    created() {
        this.chargerDocumentsEnDirect = differer(() => this.chargerDocuments());
        this.chargerCodesEnDirect = differer(() => this.chargerCodes());
        this.chercherBeneficiaireEnDirect = differer(() => this.chercherBeneficiaire(), 250);
    },

    /**
     * Choisit l'onglet indiqué dans l'adresse s'il est valide, puis charge son contenu.
     */
    mounted() {
        const onglet = new URLSearchParams(window.location.search).get("onglet");
        if (this.onglets.includes(onglet)) {
            this.onglet = onglet;
        }
        this.chargerOnglet();
    },

    methods: {
        /**
         * Met en forme une date courte selon la langue de l'interface.
         *
         * @param {string} date - Date au format ISO.
         * @returns {string} Date lisible.
         */
        formaterDate(date) {
            return new Date(date).toLocaleDateString(langueCourante(), { day: "numeric", month: "short", year: "numeric" });
        },

        /**
         * Met en forme la taille d'un fichier en ko (minimum 1) ou en Mo.
         *
         * @param {number} octets - Taille en octets.
         * @returns {string} Taille lisible.
         */
        formaterTaille(octets) {
            return octets < 1024 * 1024
                ? `${Math.max(1, Math.round(octets / 1024)).toLocaleString(langueCourante())} ko`
                : `${(octets / 1024 / 1024).toLocaleString(langueCourante(), { maximumFractionDigits: 1 })} Mo`;
        },

        /**
         * Change d'onglet, l'inscrit dans l'adresse sans recharger la page (history.replaceState)
         * et charge son contenu.
         *
         * @param {string} onglet - "documents" ou "codes".
         */
        changerOnglet(onglet) {
            this.onglet = onglet;
            this.erreur = "";
            this.succes = "";
            const url = new URL(window.location.href);
            url.searchParams.set("onglet", onglet);
            history.replaceState(null, "", url);
            this.chargerOnglet();
        },

        /**
         * Charge le contenu de l'onglet actif.
         */
        chargerOnglet() {
            if (this.onglet === "documents") {
                this.chargerDocuments();
            } else {
                this.chargerCodes();
            }
        },

        /**
         * Appelle une route de liste avec les filtres non vides en paramètres d'adresse.
         * Une seule requête « en cours » compte : une réponse plus ancienne arrivée en retard
         * est ignorée (numéro de requête comparé au dernier envoyé).
         *
         * @async
         * @param {string} chemin - Route de l'API (ex. "/admin/documents").
         * @param {Object} filtres - Filtres envoyés en paramètres (les valeurs vides sont omises).
         * @returns {Promise<?Object>} Données reçues, ou null en cas d'erreur ou de réponse dépassée.
         */
        async charger(chemin, filtres) {
            const numero = ++this.numeroRequete;
            const parametres = new URLSearchParams(Object.entries(filtres).filter(([, valeur]) => valeur !== ""));
            this.chargement = true;
            try {
                const reponse = await appelerApi(`${chemin}?${parametres}`);
                const donnees = await reponse.json();
                if (numero !== this.numeroRequete) {
                    return null;
                }
                if (!reponse.ok) {
                    this.erreur = donnees.erreur || this.$t("commun.erreur_chargement");
                    return null;
                }
                this.erreur = "";
                return donnees;
            } catch (erreur) {
                if (numero === this.numeroRequete) {
                    this.erreur = this.$t("commun.erreur_chargement");
                }
                return null;
            } finally {
                if (numero === this.numeroRequete) {
                    this.chargement = false;
                }
            }
        },

        /**
         * Charge la page courante des documents archivés.
         *
         * @async
         * @returns {Promise<void>}
         */
        async chargerDocuments() {
            const donnees = await this.charger("/admin/documents", this.filtresDocuments);
            if (donnees) {
                this.documents = donnees;
            }
        },

        /**
         * Charge la page courante des codes de dépôt.
         *
         * @async
         * @returns {Promise<void>}
         */
        async chargerCodes() {
            const donnees = await this.charger("/admin/codes", this.filtresCodes);
            if (donnees) {
                this.codes = donnees;
            }
        },

        /**
         * Filtre les documents par type et revient à la première page.
         *
         * @param {string} type - Type de document, ou "" pour tous.
         */
        choisirType(type) {
            this.filtresDocuments.type = type;
            this.filtresDocuments.page = 1;
            this.chargerDocuments();
        },

        /**
         * Passe à la page de documents précédente ou suivante.
         *
         * @param {number} sens - -1 ou +1.
         */
        changerPageDocuments(sens) {
            this.filtresDocuments.page += sens;
            this.chargerDocuments();
        },

        /**
         * Passe à la page de codes précédente ou suivante.
         *
         * @param {number} sens - -1 ou +1.
         */
        changerPageCodes(sens) {
            this.filtresCodes.page += sens;
            this.chargerCodes();
        },

        /**
         * Construit un nom de fichier sûr pour le téléchargement : titre sans accents ni caractères
         * spéciaux, en minuscules, limité à 60 caractères, suivi de l'id du document.
         *
         * @param {Object} document - Document archivé (titre et id).
         * @returns {string} Nom de fichier en .pdf.
         */
        nomFichier(document) {
            const titre = document.titre.normalize("NFD").replace(/[̀-ͯ]/g, "")
                .replace(/[^a-zA-Z0-9]+/g, "-").replace(/^-|-$/g, "").toLowerCase().slice(0, 60);
            return `${titre || "document"}-${document.id}.pdf`;
        },

        /**
         * Ouvre le PDF d'un document dans le navigateur (récupéré avec le jeton).
         *
         * @async
         * @param {Object} document - Document archivé.
         * @returns {Promise<void>}
         */
        async ouvrir(document) {
            try {
                await recupererPdf(`/documents/${document.id}/pdf`);
            } catch (erreur) {
                this.erreur = erreur.message;
            }
        },

        /**
         * Télécharge le PDF d'un document sous un nom de fichier lisible.
         *
         * @async
         * @param {Object} document - Document archivé.
         * @returns {Promise<void>}
         */
        async telecharger(document) {
            try {
                await recupererPdf(`/documents/${document.id}/pdf`, { nomFichier: this.nomFichier(document), telecharger: true });
            } catch (erreur) {
                this.erreur = erreur.message;
            }
        },

        /**
         * Ouvre le formulaire de création d'un document, vide et sans bénéficiaire.
         */
        ouvrirNouveau() {
            this.formulaire = formulaireVide();
            this.beneficiaire = null;
            this.rechercheBeneficiaire = "";
            this.propositions = [];
            this.erreurFormulaire = "";
            this.formulaireOuvert = true;
        },

        /**
         * Propose jusqu'à six utilisateurs correspondant à la recherche (au moins deux caractères).
         * Comme pour les listes, seule la dernière recherche lancée est prise en compte ;
         * une erreur réseau laisse simplement les propositions inchangées.
         *
         * @async
         * @returns {Promise<void>}
         */
        async chercherBeneficiaire() {
            const recherche = this.rechercheBeneficiaire.trim();
            const numero = ++this.numeroRechercheBeneficiaire;
            if (recherche.length < 2) {
                this.propositions = [];
                return;
            }
            this.rechercheEnCours = true;
            try {
                const reponse = await appelerApi(`/utilisateurs?${new URLSearchParams({ recherche })}`);
                const donnees = await reponse.json();
                if (numero === this.numeroRechercheBeneficiaire && reponse.ok) {
                    this.propositions = donnees.utilisateurs.slice(0, 6);
                }
            } catch (erreur) {
            } finally {
                if (numero === this.numeroRechercheBeneficiaire) {
                    this.rechercheEnCours = false;
                }
            }
        },

        /**
         * Retient l'utilisateur choisi comme bénéficiaire du document.
         *
         * @param {Object} utilisateur - Utilisateur proposé.
         */
        choisirBeneficiaire(utilisateur) {
            this.beneficiaire = utilisateur;
            this.propositions = [];
        },

        /**
         * Retire le bénéficiaire choisi et remet le curseur dans le champ de recherche.
         */
        changerBeneficiaire() {
            this.beneficiaire = null;
            this.$nextTick(() => document.getElementById("beneficiaire")?.focus());
        },

        /**
         * Crée le document administratif pour le bénéficiaire choisi (obligatoire), puis affiche
         * un message de succès et recharge la liste des documents sans filtre.
         *
         * @async
         * @returns {Promise<void>}
         */
        async creer() {
            if (!this.beneficiaire) {
                this.erreurFormulaire = this.$t("admin.documents.beneficiaire_obligatoire");
                return;
            }
            this.erreurFormulaire = "";
            this.enregistrement = true;
            try {
                const reponse = await appelerApi("/admin/documents", {
                    method: "POST",
                    body: JSON.stringify({ ...this.formulaire, utilisateur_id: this.beneficiaire.id }),
                });
                const donnees = await reponse.json();
                if (!reponse.ok) {
                    this.erreurFormulaire = donnees.erreur || this.$t("commun.erreur");
                    return;
                }
                this.formulaireOuvert = false;
                this.succes = this.$t("admin.documents.cree", {
                    titre: this.formulaire.titre,
                    personne: `${this.beneficiaire.prenom} ${this.beneficiaire.nom}`,
                });
                this.filtresDocuments = { recherche: "", type: "", page: 1 };
                await this.$nextTick();
                this.chargerDocuments();
            } catch (erreur) {
                this.erreurFormulaire = this.$t("commun.serveur_injoignable");
            } finally {
                this.enregistrement = false;
            }
        },
    },
});
