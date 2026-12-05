/**
 * @file Application Vue de la page « Mon planning » (espace/planning.php), pour les particuliers et les salariés :
 * agenda d'une semaine (lundi à dimanche) avec choix de la semaine et de l'année. Le particulier voit les sessions
 * auxquelles il est inscrit, le salarié les offres qu'il anime. Un clic sur une séance ouvre sa fiche de détail
 * (composant <fiche-offre>), avec un bouton de modification pour le salarié.
 * Les semaines suivent la norme ISO 8601 (la semaine 1 contient le 4 janvier, une semaine commence le lundi).
 * Routes API appelées : GET /api/moi/planning (particulier), GET /api/salaries/planning (salarié).
 */

/**
 * Numéro de semaine ISO 8601 d'une date : on se place sur le jeudi de la même semaine,
 * dont l'année est celle de la semaine, puis on compte les semaines depuis le 1er janvier.
 * Le calcul est fait en UTC pour ne pas être faussé par les changements d'heure.
 * @param {Date} date - Date quelconque.
 * @returns {number} Numéro de semaine (1 à 53).
 */
function numeroSemaine(date) {
    const copie = new Date(Date.UTC(date.getFullYear(), date.getMonth(), date.getDate()));
    const jour = copie.getUTCDay() || 7;
    copie.setUTCDate(copie.getUTCDate() + 4 - jour);
    const debutAnnee = new Date(Date.UTC(copie.getUTCFullYear(), 0, 1));
    return Math.ceil(((copie - debutAnnee) / 86400000 + 1) / 7);
}

/**
 * Lundi à minuit (heure locale) de la semaine qui contient la date ; dimanche compte comme le 7e jour.
 * @param {Date} date - Date quelconque.
 * @returns {Date} Une nouvelle date, la date reçue n'est pas modifiée.
 */
function lundiDeLaSemaine(date) {
    const copie = new Date(date);
    const jour = copie.getDay() || 7;
    copie.setDate(copie.getDate() - jour + 1);
    copie.setHours(0, 0, 0, 0);
    return copie;
}

/**
 * Lundi d'une semaine ISO donnée : la semaine 1 est celle du 4 janvier.
 * @param {number} semaine - Numéro de semaine ISO.
 * @param {number} annee - Année ISO.
 * @returns {Date}
 */
function dateDepuisSemaine(semaine, annee) {
    const debut = lundiDeLaSemaine(new Date(annee, 0, 4));
    debut.setDate(debut.getDate() + (semaine - 1) * 7);
    return debut;
}

/**
 * Nombre de semaines ISO d'une année (52 ou 53) : le 28 décembre est toujours dans la dernière semaine.
 * @param {number} annee - Année.
 * @returns {number}
 */
function nombreSemaines(annee) {
    return numeroSemaine(new Date(annee, 11, 28));
}

/**
 * Année ISO d'une date, c'est-à-dire l'année du jeudi de sa semaine
 * (le 1er janvier peut appartenir à la dernière semaine de l'année précédente).
 * @param {Date} date - Date quelconque.
 * @returns {number}
 */
function anneeISO(date) {
    const jeudi = lundiDeLaSemaine(date);
    jeudi.setDate(jeudi.getDate() + 3);
    return jeudi.getFullYear();
}

/**
 * Date du chargement de la page, point de départ de l'agenda.
 * @type {Date}
 */
const aujourdHui = new Date();

/**
 * Application Vue de la page, créée et montée sur #app par demarrerApp (api.js)
 * une fois le menu filtré selon le rôle et les traductions chargées.
 */
demarrerApp({
    /**
     * État de la page : années proposées (de deux ans avant à deux ans après l'année en cours),
     * semaine affichée (celle d'aujourd'hui au départ) et entrées du planning.
     * @returns {Object}
     */
    data() {
        const annees = [];
        for (let a = aujourdHui.getFullYear() - 2; a <= aujourdHui.getFullYear() + 2; a++) {
            annees.push(a);
        }

        return {
            jours: ["jour.1", "jour.2", "jour.3", "jour.4", "jour.5", "jour.6", "jour.7"],
            annees: annees,
            semaineSelectionnee: numeroSemaine(aujourdHui),
            anneeSelectionnee: anneeISO(aujourdHui),
            entrees: [],
            erreur: "",
            // Offre affichée dans la fenêtre de détail <fiche-offre> (null : fenêtre fermée)
            ficheOuverte: null,
        };
    },

    computed: {
        /**
         * Semaines de l'année choisie, avec la date de leur lundi, pour la liste de choix.
         * @returns {Array<{numero: number, date: Date}>}
         */
        semaines() {
            const resultat = [];
            for (let i = 1; i <= nombreSemaines(this.anneeSelectionnee); i++) {
                resultat.push({ numero: i, date: dateDepuisSemaine(i, this.anneeSelectionnee) });
            }
            return resultat;
        },

        /**
         * Lundi de la semaine affichée.
         * @returns {Date}
         */
        debutSemaine() {
            return dateDepuisSemaine(this.semaineSelectionnee, this.anneeSelectionnee);
        },
    },

    /**
     * Charge le planning selon le rôle, puis saute au prochain rendez-vous si la semaine en cours est vide.
     * @async
     * @returns {Promise<void>}
     */
    async mounted() {
        const chemin = roleConnecte() === "salarie" ? "/salaries/planning" : "/moi/planning";
        const reponse = await appelerApi(chemin);
        if (!reponse.ok) {
            this.erreur = t("salaries.planning.erreur_chargement");
            return;
        }
        this.entrees = await reponse.json();
        this.allerAuProchainRendezVous();
    },

    /**
     * Méthodes de la page ; formaterStatut vient de outils.js.
     */
    methods: {
        formaterStatut,

        /**
         * Entrées qui commencent le jour donné de la semaine affichée.
         * @param {number} index - Jour de la semaine, de 0 (lundi) à 6 (dimanche).
         * @returns {Array<Object>}
         */
        entreesDuJour(index) {
            const jour = new Date(this.debutSemaine);
            jour.setDate(jour.getDate() + index);
            return this.entrees.filter((e) => new Date(e.date_debut).toDateString() === jour.toDateString());
        },

        /**
         * Ouvre la fiche de détail d'une entrée du planning.
         * Le particulier reçoit déjà tous les détails dans son planning (description, dates, lieu) : l'entrée est
         * affichée telle quelle. Le planning du salarié ne contient pas la description : l'offre complète est
         * chargée depuis l'API (chargerOffre, dans assets/js/fiche-offre.js).
         * @async
         * @param {Object} entree - Entrée du planning cliquée.
         * @returns {Promise<void>}
         */
        async ouvrirFiche(entree) {
            if (roleConnecte() !== "salarie") {
                this.ficheOuverte = entree;
                return;
            }
            const offre = await chargerOffre(entree.type, entree.id);
            if (offre === null) {
                this.erreur = t("salaries.planning.erreur_chargement");
                return;
            }
            this.ficheOuverte = offre;
        },

        /**
         * Heure d'une date (« 14:30 ») dans la langue de l'utilisateur.
         * @param {string} date - Date ISO 8601.
         * @returns {string}
         */
        formaterHeure(date) {
            return new Date(date).toLocaleTimeString(langueCourante(), { hour: "2-digit", minute: "2-digit" });
        },

        /**
         * Jour et mois au format « JJ/MM », affichés sous le nom des jours.
         * @param {Date} date - Date.
         * @returns {string}
         */
        formaterJourMois(date) {
            const jour = String(date.getDate()).padStart(2, "0");
            const mois = String(date.getMonth() + 1).padStart(2, "0");
            return `${jour}/${mois}`;
        },

        /**
         * Si la semaine affichée ne contient rien, affiche la semaine du prochain rendez-vous à venir (s'il y en a un).
         * @returns {void}
         */
        allerAuProchainRendezVous() {
            const semaineVide = [0, 1, 2, 3, 4, 5, 6].every((index) => this.entreesDuJour(index).length === 0);
            const prochain = this.entrees
                .map((e) => new Date(e.date_debut))
                .filter((date) => date >= aujourdHui)
                .sort((a, b) => a - b)[0];
            if (semaineVide && prochain) {
                this.anneeSelectionnee = anneeISO(prochain);
                this.semaineSelectionnee = numeroSemaine(prochain);
            }
        },

        /**
         * Recule d'une semaine, en passant à la dernière semaine de l'année précédente si besoin.
         * @returns {void}
         */
        semainePrecedente() {
            if (this.semaineSelectionnee > 1) {
                this.semaineSelectionnee--;
            } else {
                this.anneeSelectionnee--;
                this.semaineSelectionnee = nombreSemaines(this.anneeSelectionnee);
            }
        },

        /**
         * Avance d'une semaine, en passant à la semaine 1 de l'année suivante si besoin.
         * @returns {void}
         */
        semaineSuivante() {
            if (this.semaineSelectionnee < nombreSemaines(this.anneeSelectionnee)) {
                this.semaineSelectionnee++;
            } else {
                this.anneeSelectionnee++;
                this.semaineSelectionnee = 1;
            }
        },
    },
});
