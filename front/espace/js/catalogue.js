// Catalogue des formations, ateliers et événements (particuliers), présenté comme un agenda.
// - « À la une » : les prochaines formations où il reste de la place ;
// - onglets À venir / Mes inscriptions / Passées (les passées donnent accès à l'attestation) ;
// - recherche et filtres (type, gratuit, places disponibles, cette semaine, lieu), appliqués dans la page ;
// - sessions groupées par mois ; un clic ouvre la fiche détaillée (à droite sur grand écran, en plein écran sinon).
// /espace/catalogue?offre=formation-12 ouvre directement la fiche d'une session (adresse partageable).

const GRAND_ECRAN = window.matchMedia("(min-width: 1200px)");
const SEUIL_URGENCE = 5; // « Plus que 5 places » et moins

// Recherche sans tenir compte des accents ni des majuscules
const normaliser = (texte) => (texte || "").normalize("NFD").replace(/[̀-ͯ]/g, "").toLowerCase();

demarrerApp({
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
        mesInscriptions() {
            return this.offres.filter((o) => o.inscrit);
        },

        sessionsOnglet() {
            if (this.onglet === "passees") {
                return this.passees;
            }
            return this.onglet === "mes_inscriptions" ? this.mesInscriptions : this.offres;
        },

        lieux() {
            return [...new Set(this.sessionsOnglet.map((o) => o.lieu).filter(Boolean))].sort((a, b) => a.localeCompare(b));
        },

        filtresActifs() {
            return Boolean(this.recherche.trim() || this.typeFiltre || this.lieuFiltre
                || this.gratuitSeulement || this.placesSeulement || this.semaineSeulement);
        },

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

        // Sessions groupées par mois, dans l'ordre reçu (à venir : du plus proche ; passées : du plus récent)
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

        // À la une : les 3 prochaines formations où il reste de la place (complétées par d'autres sessions s'il en manque)
        aLaUne() {
            if (this.onglet !== "a_venir" || this.filtresActifs) {
                return [];
            }
            const disponibles = this.offres.filter((o) => !o.inscrit && !this.complet(o));
            const formations = disponibles.filter((o) => o.type === "formation");
            return [...formations, ...disponibles.filter((o) => o.type !== "formation")].slice(0, 3);
        },

        messageVide() {
            if (this.filtresActifs) {
                return t("catalogue.aucune_correspondance");
            }
            return t(`catalogue.vide.${this.onglet}`);
        },
    },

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

        // Après une inscription : la fiche ouverte reprend les nouvelles données (inscrit, places)
        rafraichirSelection(liste) {
            if (this.selection) {
                this.selection = liste.find((o) => this.cle(o) === this.cle(this.selection)) || null;
            }
        },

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

        effacerFiltres() {
            this.recherche = "";
            this.typeFiltre = "";
            this.lieuFiltre = "";
            this.gratuitSeulement = false;
            this.placesSeulement = false;
            this.semaineSeulement = false;
        },

        cle(o) {
            return `${o.type}-${o.id}`;
        },

        estChoisie(o) {
            return Boolean(this.selection) && this.cle(this.selection) === this.cle(o);
        },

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

        fermer() {
            this.selection = null;
            this.mettreAJourAdresse();
        },

        mettreAJourAdresse() {
            const adresse = this.selection && this.onglet !== "passees" ? `?offre=${this.cle(this.selection)}` : window.location.pathname;
            history.replaceState(null, "", adresse);
        },

        complet(o) {
            return o.places_restantes !== null && o.places_restantes <= 0;
        },

        etatPlaces(o) {
            if (this.complet(o)) {
                return "complet";
            }
            return o.places_restantes <= SEUIL_URGENCE ? "urgent" : "ok";
        },

        textePlaces(o) {
            if (this.complet(o)) {
                return t("catalogue.complet");
            }
            if (o.places_restantes <= SEUIL_URGENCE) {
                return t("catalogue.plus_que", { n: o.places_restantes }, o.places_restantes);
            }
            return t("catalogue.places_sur", { restantes: o.places_restantes, total: o.nb_places });
        },

        remplissage(o) {
            if (!o.nb_places) {
                return 0;
            }
            return Math.min(100, Math.round(((o.nb_places - o.places_restantes) / o.nb_places) * 100));
        },

        alerteUne(o) {
            if (o.places_restantes !== null && o.places_restantes <= SEUIL_URGENCE) {
                return t("catalogue.plus_que", { n: o.places_restantes }, o.places_restantes);
            }
            return t("offre." + o.type);
        },

        prix(o) {
            return formaterPrix(o.tarif);
        },

        jour(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { day: "2-digit" });
        },

        jourSemaine(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { weekday: "short" });
        },

        heure(valeur) {
            return new Date(valeur).toLocaleTimeString(langueCourante(), { hour: "2-digit", minute: "2-digit" });
        },

        // « 15:00 – 18:00 » le même jour, « 15:00 » seulement sinon (la durée en jours est dans la fiche)
        horaire(o) {
            const debut = new Date(o.date_debut);
            const fin = o.date_fin ? new Date(o.date_fin) : null;
            if (fin && fin > debut && fin.toDateString() === debut.toDateString()) {
                return `${this.heure(debut)} – ${this.heure(fin)}`;
            }
            return this.heure(debut);
        },

        // « 3 h », « 2 h 30 », ou un nombre de jours pour une session sur plusieurs jours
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

        dateCourte(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { weekday: "short", day: "numeric", month: "short" });
        },

        dateLongue(valeur) {
            return new Date(valeur).toLocaleDateString(langueCourante(), { weekday: "long", day: "numeric", month: "long", year: "numeric" });
        },

        initiales(nom) {
            return (nom || "").split(/\s+/).filter(Boolean).slice(0, 2).map((mot) => mot[0].toUpperCase()).join("");
        },

        // Formation payante : passage par la page de paiement, l'inscription est faite une fois le paiement confirmé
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
