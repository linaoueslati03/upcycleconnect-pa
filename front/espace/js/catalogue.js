/**
 * @file Application Vue de la page « Catalogue » (espace/catalogue.php), réservée aux particuliers :
 * formations, ateliers et événements publiés, présentés comme un agenda.
 * - « À la une » : les prochaines formations où il reste de la place ;
 * - onglets À venir / Mes inscriptions / Passées (les passées donnent accès à l'attestation) ;
 * - recherche et filtres (type, gratuit, places disponibles, cette semaine, lieu), appliqués dans la page ;
 * - sessions groupées par mois ; un clic ouvre la fiche détaillée (à droite sur grand écran, en plein écran sinon).
 * L'adresse /espace/catalogue?offre=formation-12 ouvre directement la fiche d'une session (adresse partageable).
 * Routes API appelées : GET /api/catalogue (et ?vue=passees), POST /api/inscriptions (session gratuite),
 * POST /api/commandes (formation payante, via demarrerAchat), GET /api/documents/{id}/pdf (attestation).
 */

/**
 * Requête média des grands écrans : la liste et la fiche y sont affichées côte à côte.
 * @type {MediaQueryList}
 */
const GRAND_ECRAN = window.matchMedia("(min-width: 1200px)");

/**
 * Nombre de places restantes à partir duquel la session est signalée comme presque complète.
 * @type {number}
 */
const SEUIL_URGENCE = 5; // « Plus que 5 places » et moins

/**
 * Prépare un texte pour la recherche sans tenir compte des accents ni des majuscules :
 * la décomposition NFD sépare chaque lettre de son accent, puis les accents (U+0300 à U+036F) sont retirés.
 * @param {?string} texte - Texte à normaliser.
 * @returns {string}
 */
const normaliser = (texte) => (texte || "").normalize("NFD").replace(/[̀-ͯ]/g, "").toLowerCase();

/**
 * Application Vue de la page, créée et montée sur #app par demarrerApp (api.js)
 * une fois le menu filtré selon le rôle et les traductions chargées.
 */
demarrerApp({
    /**
     * État de la page : sessions à venir et passées (chargées seulement à la première ouverture de l'onglet),
     * onglet et filtres choisis, session ouverte (`selection`) et achat en cours (clé de la session).
     * @returns {Object}
     */
    data() {
        return {
            offres: [],
            passees: [],
            passeesChargees: false,
            onglets: ["a_venir", "mes_inscriptions", "passees"],
            onglet: "a_venir",
            typesOffre: TYPES_OFFRE,

            recherche: "",
            typeFiltre: "",
            lieuFiltre: "",
            gratuitSeulement: false,
            placesSeulement: false,
            semaineSeulement: false,

            selection: null,
            chargement: true,
            envoi: false,
            achatEnCours: null,
            erreur: "",
            message: "",
        };
    },

    computed: {
        /**
         * Sessions à venir auxquelles l'utilisateur est inscrit.
         * @returns {Array<Object>}
         */
        mesInscriptions() {
            return this.offres.filter((o) => o.inscrit);
        },

        /**
         * Sessions de l'onglet actif, avant filtrage.
         * @returns {Array<Object>}
         */
        sessionsOnglet() {
            if (this.onglet === "passees") {
                return this.passees;
            }
            return this.onglet === "mes_inscriptions" ? this.mesInscriptions : this.offres;
        },

        /**
         * Lieux distincts des sessions de l'onglet, triés, pour le filtre « lieu ».
         * @returns {Array<string>}
         */
        lieux() {
            return [...new Set(this.sessionsOnglet.map((o) => o.lieu).filter(Boolean))].sort((a, b) => a.localeCompare(b));
        },

        /**
         * Indique si au moins un filtre ou une recherche est actif.
         * @returns {boolean}
         */
        filtresActifs() {
            return Boolean(this.recherche.trim() || this.typeFiltre || this.lieuFiltre
                || this.gratuitSeulement || this.placesSeulement || this.semaineSeulement);
        },

        /**
         * Sessions de l'onglet qui contiennent tous les mots recherchés (titre, description, lieu, animateur)
         * et respectent les filtres. Les filtres « places disponibles » et « cette semaine » sont ignorés
         * dans l'onglet des sessions passées, où ils n'ont pas de sens.
         * @returns {Array<Object>}
         */
        sessionsFiltrees() {
            const mots = normaliser(this.recherche.trim()).split(/\s+/).filter(Boolean);
            const dansUneSemaine = Date.now() + 7 * 24 * 3600 * 1000;
            return this.sessionsOnglet.filter((o) => {
                const texte = normaliser([o.titre, o.description, o.lieu, o.animateur].join(" "));
                return mots.every((mot) => texte.includes(mot))
                    && (!this.typeFiltre || o.type === this.typeFiltre)
                    && (!this.lieuFiltre || o.lieu === this.lieuFiltre)
                    && (!this.gratuitSeulement || !o.tarif)
                    && (this.onglet === "passees" || !this.placesSeulement || !this.complet(o))
                    && (this.onglet === "passees" || !this.semaineSeulement || new Date(o.date_debut) <= dansUneSemaine);
            });
        },

        /**
         * Sessions filtrées groupées par mois, dans l'ordre reçu de l'API (à venir : de la plus proche ;
         * passées : de la plus récente). Un nouveau groupe commence dès que le mois change.
         * @returns {Array<{cle: string, titre: string, sessions: Array<Object>}>}
         */
        parMois() {
            const groupes = [];
            for (const o of this.sessionsFiltrees) {
                const date = new Date(o.date_debut);
                const cle = `${date.getFullYear()}-${date.getMonth()}`;
                let groupe = groupes[groupes.length - 1];
                if (!groupe || groupe.cle !== cle) {
                    const titre = date.toLocaleDateString(langueCourante(), { month: "long", year: "numeric" });
                    groupe = { cle, titre, sessions: [] };
                    groupes.push(groupe);
                }
                groupe.sessions.push(o);
            }
            return groupes;
        },

        /**
         * Sessions « À la une » : les 3 prochaines formations où il reste de la place, complétées par d'autres
         * sessions s'il en manque. Masqué hors de l'onglet « À venir » ou quand un filtre est actif.
         * @returns {Array<Object>}
         */
        aLaUne() {
            if (this.onglet !== "a_venir" || this.filtresActifs) {
                return [];
            }
            const disponibles = this.offres.filter((o) => !o.inscrit && !this.complet(o));
            const formations = disponibles.filter((o) => o.type === "formation");
            return [...formations, ...disponibles.filter((o) => o.type !== "formation")].slice(0, 3);
        },

        /**
         * Message affiché quand aucune session n'est à montrer : propre à l'onglet, ou « aucune correspondance » avec des filtres.
         * @returns {string}
         */
        messageVide() {
            if (this.filtresActifs) {
                return t("catalogue.aucune_correspondance");
            }
            return t(`catalogue.vide.${this.onglet}`);
        },
    },

    /**
     * Charge les sessions, ouvre celle demandée dans l'adresse (sinon la première sur grand écran),
     * et ferme la fiche avec Échap sur petit écran.
     * @async
     * @returns {Promise<void>}
     */
    async mounted() {
        await this.chargerOffres();
        this.chargement = false;

        // Fiche demandée dans l'adresse, sinon la première session sur grand écran
        const demandee = new URLSearchParams(window.location.search).get("offre");
        const offre = demandee && this.offres.find((o) => this.cle(o) === demandee);
        if (offre) {
            this.ouvrir(offre);
        } else if (GRAND_ECRAN.matches && this.offres.length) {
            this.selection = this.offres[0];
        }

        document.addEventListener("keydown", (evenement) => {
            if (evenement.key === "Escape" && this.selection && !GRAND_ECRAN.matches) {
                this.fermer();
            }
        });
    },

    methods: {
        /**
         * Charge les sessions à venir et met à jour la fiche ouverte.
         * @async
         * @returns {Promise<void>}
         */
        async chargerOffres() {
            try {
                const reponse = await appelerApi("/catalogue");
                if (!reponse.ok) {
                    throw new Error();
                }
                this.offres = await reponse.json();
                this.rafraichirSelection(this.offres);
            } catch (erreur) {
                this.erreur = t("catalogue.erreur_chargement");
            }
        },

        /**
         * Charge les sessions passées de l'utilisateur (avec l'identifiant de leur attestation).
         * @async
         * @returns {Promise<void>}
         */
        async chargerPassees() {
            try {
                const reponse = await appelerApi("/catalogue?vue=passees");
                if (!reponse.ok) {
                    throw new Error();
                }
                this.passees = await reponse.json();
                this.passeesChargees = true;
            } catch (erreur) {
                this.erreur = t("catalogue.erreur_chargement");
            }
        },

        /**
         * Remplace la session ouverte par sa version à jour dans la liste (après une inscription :
         * inscrit, places restantes), ou ferme la fiche si elle n'y figure plus.
         * @param {Array<Object>} liste - Sessions rechargées.
         * @returns {void}
         */
        rafraichirSelection(liste) {
            if (this.selection) {
                this.selection = liste.find((o) => this.cle(o) === this.cle(this.selection)) || null;
            }
        },

        /**
         * Change d'onglet : charge les sessions passées à la première visite, vide le filtre de lieu
         * (les lieux diffèrent d'un onglet à l'autre) et ouvre la première session sur grand écran.
         * @async
         * @param {string} onglet - « a_venir », « mes_inscriptions » ou « passees ».
         * @returns {Promise<void>}
         */
        async changerOnglet(onglet) {
            this.onglet = onglet;
            this.message = "";
            this.lieuFiltre = "";
            if (onglet === "passees" && !this.passeesChargees) {
                this.chargement = true;
                await this.chargerPassees();
                this.chargement = false;
            }
            const premiere = this.sessionsFiltrees[0];
            this.selection = GRAND_ECRAN.matches && premiere ? premiere : null;
            this.mettreAJourAdresse();
        },

        /**
         * Remet la recherche et tous les filtres à zéro.
         * @returns {void}
         */
        effacerFiltres() {
            this.recherche = "";
            this.typeFiltre = "";
            this.lieuFiltre = "";
            this.gratuitSeulement = false;
            this.placesSeulement = false;
            this.semaineSeulement = false;
        },

        /**
         * Clé unique d'une session (« formation-12 ») : les identifiants ne sont uniques que par type d'offre.
         * @param {Object} o - Session.
         * @returns {string}
         */
        cle(o) {
            return `${o.type}-${o.id}`;
        },

        /**
         * Indique si la session est celle ouverte dans la fiche.
         * @param {Object} o - Session.
         * @returns {boolean}
         */
        estChoisie(o) {
            return Boolean(this.selection) && this.cle(this.selection) === this.cle(o);
        },

        /**
         * Ouvre la fiche d'une session, met l'adresse à jour, et place le défilement en haut de la fiche
         * (grand écran) ou le focus sur le bouton de fermeture (petit écran).
         * @param {Object} o - Session.
         * @returns {void}
         */
        ouvrir(o) {
            this.selection = o;
            this.message = "";
            this.erreur = "";
            this.mettreAJourAdresse();
            this.$nextTick(() => {
                const fiche = document.querySelector(".fiche-session");
                if (!fiche) {
                    return;
                }
                if (GRAND_ECRAN.matches) {
                    fiche.scrollTop = 0;
                } else {
                    fiche.querySelector(".fermer-fiche").focus();
                }
            });
        },

        /**
         * Ferme la fiche et retire ?offre= de l'adresse.
         * @returns {void}
         */
        fermer() {
            this.selection = null;
            this.mettreAJourAdresse();
        },

        /**
         * Écrit ?offre=<clé> dans l'adresse sans recharger la page (pas pour une session passée,
         * absente de la liste chargée à l'ouverture de la page).
         * @returns {void}
         */
        mettreAJourAdresse() {
            const adresse = this.selection && this.onglet !== "passees" ? `?offre=${this.cle(this.selection)}` : window.location.pathname;
            history.replaceState(null, "", adresse);
        },

        /**
         * Indique si la session est complète ; places_restantes vaut null pour une session sans limite de places.
         * @param {Object} o - Session.
         * @returns {boolean}
         */
        complet(o) {
            return o.places_restantes !== null && o.places_restantes <= 0;
        },

        /**
         * État des places pour la couleur de l'indicateur : « complet », « urgent » ou « ok ».
         * @param {Object} o - Session.
         * @returns {string}
         */
        etatPlaces(o) {
            if (this.complet(o)) {
                return "complet";
            }
            return o.places_restantes <= SEUIL_URGENCE ? "urgent" : "ok";
        },

        /**
         * Texte des places restantes (« Complet », « Plus que 3 places », « 12 places sur 20 »).
         * @param {Object} o - Session.
         * @returns {string}
         */
        textePlaces(o) {
            if (this.complet(o)) {
                return t("catalogue.complet");
            }
            if (o.places_restantes <= SEUIL_URGENCE) {
                return t("catalogue.plus_que", { n: o.places_restantes }, o.places_restantes);
            }
            return t("catalogue.places_sur", { restantes: o.places_restantes, total: o.nb_places });
        },

        /**
         * Taux de remplissage de la session en pourcentage (0 sans nombre de places), pour la barre de progression.
         * @param {Object} o - Session.
         * @returns {number}
         */
        remplissage(o) {
            if (!o.nb_places) {
                return 0;
            }
            return Math.min(100, Math.round(((o.nb_places - o.places_restantes) / o.nb_places) * 100));
        },

        /**
         * Pastille d'une carte « À la une » : alerte de places si la session est presque complète, sinon son type.
         * @param {Object} o - Session.
         * @returns {string}
         */
        alerteUne(o) {
            if (o.places_restantes !== null && o.places_restantes <= SEUIL_URGENCE) {
                return t("catalogue.plus_que", { n: o.places_restantes }, o.places_restantes);
            }
            return t("offre." + o.type);
        },

        /**
         * Tarif de la session (« Gratuit » s'il est nul).
         * @param {Object} o - Session.
         * @returns {string}
         */
        prix(o) {
            return formaterPrix(o.tarif);
        },

        /**
         * Jour du mois sur deux chiffres, pour la pastille de date.
         * @param {string} valeur - Date ISO 8601.
         * @returns {string}
         */
        jour(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { day: "2-digit" });
        },

        /**
         * Jour de la semaine abrégé (« lun. »).
         * @param {string} valeur - Date ISO 8601.
         * @returns {string}
         */
        jourSemaine(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { weekday: "short" });
        },

        /**
         * Heure d'une date (« 15:00 »).
         * @param {string|Date} valeur - Date.
         * @returns {string}
         */
        heure(valeur) {
            return new Date(valeur).toLocaleTimeString(langueCourante(), { hour: "2-digit", minute: "2-digit" });
        },

        /**
         * Horaire d'une session : « 15:00 – 18:00 » si elle finit le même jour, « 15:00 » seulement sinon
         * (la durée en jours est indiquée dans la fiche).
         * @param {Object} o - Session.
         * @returns {string}
         */
        horaire(o) {
            const debut = new Date(o.date_debut);
            const fin = o.date_fin ? new Date(o.date_fin) : null;
            if (fin && fin > debut && fin.toDateString() === debut.toDateString()) {
                return `${this.heure(debut)} – ${this.heure(fin)}`;
            }
            return this.heure(debut);
        },

        /**
         * Durée d'une session : « 3 h », « 2 h 30 », « 45 min », ou un nombre de jours au-delà de 24 heures.
         * @param {Object} o - Session.
         * @returns {string} La durée, ou une chaîne vide sans date de fin valide.
         */
        duree(o) {
            if (!o.date_fin) {
                return "";
            }
            const minutes = Math.round((new Date(o.date_fin) - new Date(o.date_debut)) / 60000);
            if (minutes <= 0) {
                return "";
            }
            if (minutes >= 24 * 60) {
                const jours = Math.round(minutes / (24 * 60));
                return t("catalogue.fiche.jours", { n: jours }, jours);
            }
            const heures = Math.floor(minutes / 60);
            const reste = minutes % 60;
            if (!heures) {
                return `${reste} min`;
            }
            return reste ? `${heures} h ${String(reste).padStart(2, "0")}` : `${heures} h`;
        },

        /**
         * Date abrégée (« lun. 3 mars »).
         * @param {string} valeur - Date ISO 8601.
         * @returns {string}
         */
        dateCourte(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { weekday: "short", day: "numeric", month: "short" });
        },

        /**
         * Date complète (« lundi 3 mars 2026 »).
         * @param {string} valeur - Date ISO 8601.
         * @returns {string}
         */
        dateLongue(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { weekday: "long", day: "numeric", month: "long", year: "numeric" });
        },

        /**
         * Initiales (deux au plus) de l'animateur, affichées dans son avatar.
         * @param {?string} nom - Nom complet.
         * @returns {string}
         */
        initiales(nom) {
            return (nom || "").split(/\s+/).filter(Boolean).slice(0, 2).map((mot) => mot[0].toUpperCase()).join("");
        },

        /**
         * Formation payante : crée la commande et redirige vers le paiement Stripe (demarrerAchat, outils.js).
         * L'inscription n'est faite par le serveur qu'une fois le paiement confirmé.
         * @async
         * @param {Object} offre - Session à acheter.
         * @returns {Promise<void>}
         */
        async payerEtInscrire(offre) {
            this.erreur = "";
            this.message = "";
            this.achatEnCours = this.cle(offre);
            const erreur = await demarrerAchat(offre.type, offre.id);
            if (erreur) {
                this.erreur = erreur;
                this.achatEnCours = null;
            }
        },

        /**
         * Inscrit l'utilisateur à une session gratuite, puis recharge les sessions (places, inscription).
         * @async
         * @param {Object} offre - Session choisie.
         * @returns {Promise<void>}
         */
        async inscrire(offre) {
            this.erreur = "";
            this.message = "";
            this.envoi = true;
            try {
                const reponse = await appelerApi("/inscriptions", {
                    method: "POST",
                    body: JSON.stringify({ type_offre: offre.type, offre_id: offre.id }),
                });
                if (!reponse.ok) {
                    this.erreur = await messageErreur(reponse);
                    return;
                }
                this.message = t("catalogue.inscription_confirmee", { titre: offre.titre });
                await this.chargerOffres();
            } catch (erreur) {
                this.erreur = t("commun.serveur_injoignable");
            } finally {
                this.envoi = false;
            }
        },

        /**
         * Ouvre l'attestation PDF d'une session passée dans un nouvel onglet (recupererPdf, api.js).
         * @async
         * @param {Object} offre - Session passée.
         * @returns {Promise<void>}
         */
        async telechargerAttestation(offre) {
            this.erreur = "";
            try {
                await recupererPdf(`/documents/${offre.attestation_id}/pdf`, { nomFichier: `attestation-${this.cle(offre)}.pdf` });
            } catch (erreur) {
                this.erreur = erreur.message;
            }
        },
    },
});
