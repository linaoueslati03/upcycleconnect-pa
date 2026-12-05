/**
 * @file Cloche de notifications de l'espace (particuliers, professionnels, salariés), chargée par inclus/entete.php
 * et démarrée par demarrerApp (api.js).
 * Les notifications sont enregistrées par l'API à chaque notifierUtilisateur() : elles s'affichent ici
 * même sans HTTPS ni OneSignal. Le compteur est rafraîchi toutes les minutes.
 * Le panneau est construit en JavaScript simple (hors de Vue) et les textes y sont insérés avec textContent,
 * jamais comme du HTML.
 * Routes API appelées : GET /api/moi/notifications, PUT /api/moi/notifications/{id}/lue, PUT /api/moi/notifications/lues.
 */

/**
 * Intervalle de rafraîchissement du compteur, en millisecondes (une minute).
 * @type {number}
 */
const DELAI_RAFRAICHISSEMENT_NOTIFICATIONS = 60000;

/**
 * Objet qui gère la cloche : bouton, compteur de non-lues et panneau déroulant.
 * @type {Object}
 * @property {?HTMLElement} bouton - Bouton #cloche-notifications de l'en-tête.
 * @property {?HTMLElement} compteur - Pastille du nombre de non-lues.
 * @property {?HTMLElement} panneau - Panneau #panneau-notifications.
 * @property {Array<Object>} notifications - Dernières notifications renvoyées par l'API.
 * @property {number} nonLues - Nombre de notifications non lues.
 */
const clocheNotifications = {
    bouton: null,
    compteur: null,
    panneau: null,
    notifications: [],
    nonLues: 0,

    /**
     * Récupère les notifications (GET /api/moi/notifications), met à jour le compteur et, s'il est ouvert, le panneau.
     * Les erreurs sont ignorées : la cloche réessaiera au prochain rafraîchissement.
     * @async
     * @returns {Promise<void>}
     */
    async charger() {
        try {
            const reponse = await appelerApi("/moi/notifications");
            if (!reponse.ok) {
                return;
            }
            const donnees = await reponse.json();
            this.notifications = donnees.notifications;
            this.nonLues = donnees.non_lues;
            this.afficherCompteur();
            if (!this.panneau.hidden) {
                this.remplirPanneau();
            }
        } catch (erreur) {
        }
    },

    /**
     * Affiche le nombre de non-lues (limité à « 99+ ») et met à jour le libellé accessible du bouton.
     */
    afficherCompteur() {
        this.compteur.hidden = this.nonLues === 0;
        this.compteur.textContent = this.nonLues > 99 ? "99+" : String(this.nonLues);
        const libelle = t("notifications_site.titre") + (this.nonLues ? ` (${t("notifications_site.non_lues", { nombre: this.nonLues })})` : "");
        this.bouton.setAttribute("aria-label", libelle);
        this.bouton.title = libelle;
    },

    /**
     * Reconstruit la liste du panneau : une entrée par notification (lien si elle en a un), ou un message
     * « aucune notification ». Cliquer une notification la marque comme lue.
     */
    remplirPanneau() {
        const liste = this.panneau.querySelector("ul");
        liste.replaceChildren();
        this.panneau.querySelector(".tout-lu").hidden = this.nonLues === 0;
        if (this.notifications.length === 0) {
            const vide = document.createElement("li");
            vide.className = "notification-vide";
            vide.textContent = t("notifications_site.aucune");
            liste.append(vide);
            return;
        }
        for (const n of this.notifications) {
            const element = document.createElement("li");
            element.className = n.lue ? "" : "non-lue";
            const lien = document.createElement(n.lien ? "a" : "div");
            lien.className = "notification";
            if (n.lien) {
                lien.href = n.lien;
            }
            const titre = document.createElement("strong");
            titre.textContent = traduireTexteApi("notifications_api", n.titre);
            const message = document.createElement("span");
            message.textContent = traduireTexteApi("notifications_api", n.message);
            const date = document.createElement("time");
            date.dateTime = n.date_creation;
            date.textContent = new Date(n.date_creation).toLocaleString(langueCourante(), {
                day: "numeric", month: "short", hour: "2-digit", minute: "2-digit",
            });
            lien.append(titre, message, date);
            lien.addEventListener("click", () => this.marquerLue(n));
            element.append(lien);
            liste.append(element);
        }
    },

    /**
     * Marque une notification comme lue : l'affichage est mis à jour tout de suite, puis l'API est prévenue
     * (PUT /api/moi/notifications/{id}/lue).
     * @async
     * @param {Object} notification - Notification cliquée.
     * @returns {Promise<void>}
     */
    async marquerLue(notification) {
        if (notification.lue) {
            return;
        }
        notification.lue = true;
        this.nonLues = Math.max(0, this.nonLues - 1);
        this.afficherCompteur();
        try {
            await appelerApi(`/moi/notifications/${notification.id}/lue`, { method: "PUT" });
        } catch (erreur) {
        }
    },

    /**
     * Marque toutes les notifications comme lues (PUT /api/moi/notifications/lues), affichage mis à jour d'abord.
     * @async
     * @returns {Promise<void>}
     */
    async toutMarquerLu() {
        this.notifications.forEach((n) => { n.lue = true; });
        this.nonLues = 0;
        this.afficherCompteur();
        this.remplirPanneau();
        try {
            await appelerApi("/moi/notifications/lues", { method: "PUT" });
        } catch (erreur) {
        }
    },

    /**
     * Ouvre ou ferme le panneau ; à l'ouverture, affiche les données connues puis les recharge.
     * @param {boolean} [ouvrir] - Vrai pour ouvrir, faux pour fermer ; par défaut, inverse l'état actuel.
     */
    basculer(ouvrir = this.panneau.hidden) {
        this.panneau.hidden = !ouvrir;
        this.bouton.setAttribute("aria-expanded", String(ouvrir));
        if (ouvrir) {
            this.remplirPanneau();
            this.charger();
        }
    },

    /**
     * Active la cloche si la page en a une et si le rôle connecté reçoit ces notifications
     * (pas les administrateurs) : traduit les textes, branche les clics et la touche Échap,
     * charge les notifications puis les rafraîchit chaque minute.
     */
    demarrer() {
        this.bouton = document.getElementById("cloche-notifications");
        if (!this.bouton || !["particulier", "professionnel", "salarie"].includes(roleConnecte())) {
            return;
        }
        this.compteur = this.bouton.querySelector(".compteur-notifications");
        this.panneau = document.getElementById("panneau-notifications");
        this.panneau.querySelector("h2").textContent = t("notifications_site.titre");
        const toutLu = this.panneau.querySelector(".tout-lu");
        toutLu.textContent = t("notifications_site.tout_lu");
        toutLu.addEventListener("click", () => this.toutMarquerLu());
        this.bouton.hidden = false;
        this.bouton.addEventListener("click", (e) => {
            e.stopPropagation();
            this.basculer();
        });
        // Fermeture au clic à côté ou avec Échap
        document.addEventListener("click", (e) => {
            if (!this.panneau.hidden && !this.panneau.contains(e.target)) {
                this.basculer(false);
            }
        });
        document.addEventListener("keydown", (e) => {
            if (e.key === "Escape" && !this.panneau.hidden) {
                this.basculer(false);
                this.bouton.focus();
            }
        });
        this.charger();
        setInterval(() => this.charger(), DELAI_RAFRAICHISSEMENT_NOTIFICATIONS);
    },
};
