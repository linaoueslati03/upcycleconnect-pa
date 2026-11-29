/**
 * @file Notifications push OneSignal (SDK web v16), chargé par inclus/onesignal.php dans les espaces connectés.
 * inclus/onesignal.php définit window.ONESIGNAL_APP_ID (variable d'environnement du serveur) et charge le SDK.
 * Au chargement : initialisation, puis le navigateur est rattaché au compte connecté (External ID = id utilisateur),
 * ce qui permet à l'API d'envoyer une notification à un utilisateur précis.
 * « notificationsPush » donne l'état réel des notifications à la page Mon compte et permet de les activer
 * ou de les désactiver.
 */

/**
 * File d'attente prévue par OneSignal : les fonctions qu'on y ajoute sont exécutées une fois le SDK chargé
 * (il est chargé en « defer », possiblement après ce script).
 * @type {Array<Function>}
 */
window.OneSignalDeferred = window.OneSignalDeferred || [];

/**
 * Fonction qui résout la promesse {@link window.oneSignalPret}, conservée pour l'appeler depuis l'initialisation.
 * @type {Function}
 */
let resoudreOneSignal;
/**
 * Promesse résolue avec l'objet OneSignal une fois prêt, ou avec null s'il n'est pas utilisable
 * (identifiant d'application absent, initialisation en échec).
 * @type {Promise<?Object>}
 */
window.oneSignalPret = new Promise((resoudre) => {
    resoudreOneSignal = resoudre;
});

/*
 * Sans identifiant d'application (variable ONESIGNAL_APP_ID vide), OneSignal est désactivé.
 * Sinon : initialisation, puis rattachement de l'appareil à l'utilisateur connecté (OneSignal.login).
 * En cas d'échec, le message est gardé dans window.oneSignalErreur pour l'afficher sur Mon compte.
 */
if (!window.ONESIGNAL_APP_ID) {
    console.warn("OneSignal : ONESIGNAL_APP_ID n'est pas configuré.");
    resoudreOneSignal(null);
} else {
    window.OneSignalDeferred.push(async function (OneSignal) {
        try {
            await OneSignal.init({ appId: window.ONESIGNAL_APP_ID });
            const userId = localStorage.getItem("user_id");
            if (userId) {
                await OneSignal.login(String(userId));
            }
            resoudreOneSignal(OneSignal);
        } catch (erreur) {
            console.error("OneSignal : initialisation impossible :", erreur);
            window.oneSignalErreur = String(erreur && erreur.message ? erreur.message : erreur);
            resoudreOneSignal(null);
        }
    });
}

/**
 * Fonctions utilisées par la page Mon compte pour afficher et changer l'état des notifications push.
 * @type {Object}
 */
const notificationsPush = {
    /**
     * Attend OneSignal, au plus « delai » ms (le script peut être bloqué ou hors ligne).
     * @async
     * @param {number} [delai=8000] - Attente maximale en millisecondes.
     * @returns {Promise<?Object>} L'objet OneSignal, ou null.
     */
    async sdk(delai = 8000) {
        return Promise.race([window.oneSignalPret, new Promise((resoudre) => setTimeout(() => resoudre(null), delai))]);
    },

    /**
     * État des notifications push pour ce navigateur.
     * @async
     * @returns {Promise<string>} « activees », « desactivees », « bloquees » (refus du navigateur),
     * « erreur » (OneSignal n'a pas démarré) ou « indisponibles » (navigateur non compatible, OneSignal non configuré).
     */
    async etat() {
        const OneSignal = await this.sdk();
        if (!OneSignal && window.oneSignalErreur) {
            return "erreur";
        }
        if (!OneSignal || !OneSignal.Notifications.isPushSupported()) {
            return "indisponibles";
        }
        if (OneSignal.Notifications.permissionNative === "denied") {
            return "bloquees";
        }
        return OneSignal.Notifications.permission && OneSignal.User.PushSubscription.optedIn ? "activees" : "desactivees";
    },

    /**
     * Active les notifications : demande l'autorisation du navigateur si besoin, puis abonne l'appareil.
     * @async
     * @returns {Promise<string>} Le nouvel état (voir etat()).
     */
    async activer() {
        const OneSignal = await this.sdk();
        if (!OneSignal) {
            return "indisponibles";
        }
        if (!OneSignal.Notifications.permission) {
            await OneSignal.Notifications.requestPermission();
        }
        if (OneSignal.Notifications.permission && !OneSignal.User.PushSubscription.optedIn) {
            await OneSignal.User.PushSubscription.optIn();
        }
        return this.etat();
    },

    /**
     * Désabonne l'appareil des notifications push (l'autorisation du navigateur reste inchangée).
     * @async
     * @returns {Promise<string>} Le nouvel état (voir etat()).
     */
    async desactiver() {
        const OneSignal = await this.sdk();
        if (OneSignal) {
            await OneSignal.User.PushSubscription.optOut();
        }
        return this.etat();
    },

    /**
     * Prévient la page quand l'état change (autorisation donnée ou retirée ailleurs, abonnement mis à jour).
     * @async
     * @param {function(string): void} rappel - Fonction appelée avec le nouvel état.
     * @returns {Promise<void>}
     */
    async surChangement(rappel) {
        const OneSignal = await this.sdk();
        if (!OneSignal) {
            return;
        }
        OneSignal.Notifications.addEventListener("permissionChange", () => this.etat().then(rappel));
        OneSignal.User.PushSubscription.addEventListener("change", () => this.etat().then(rappel));
    },
};

/**
 * Détache l'appareil de l'utilisateur dans OneSignal à la déconnexion (appelée par deconnecter() dans api.js),
 * pour qu'il ne reçoive plus les notifications de ce compte.
 */
function deconnecterOneSignal() {
    if (!window.OneSignalDeferred) return;

    window.OneSignalDeferred.push(async function (OneSignal) {
        try {
            await OneSignal.logout();
        } catch (erreur) {
            console.error("Erreur de déconnexion OneSignal :", erreur);
        }
    });
}
