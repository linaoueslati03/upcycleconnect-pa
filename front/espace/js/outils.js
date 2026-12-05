/**
 * @file Constantes et fonctions utilitaires partagées par toutes les pages de l'espace utilisateur
 * (particulier, professionnel, salarié). Chargé par espace/inclus/espace.php avant le script propre
 * à chaque page : ses fonctions sont donc globales et réutilisées dans les `methods` des applications Vue.
 * Routes API appelées : POST /api/commandes (demarrerAchat), et la route passée en paramètre
 * pour les photos privées et l'envoi de fichiers.
 */

/**
 * Statuts qu'un particulier peut donner à son annonce, dans l'ordre de son cycle de vie
 * (liste de choix du formulaire de « Mes annonces »).
 * @type {Array<string>}
 */
const STATUTS_ANNONCE = ["en_ligne", "reservee", "cedee"];

/**
 * Types d'offres proposées par les salariés (formations, ateliers, événements),
 * utilisés par le filtre « type » du catalogue.
 * @type {Array<string>}
 */
const TYPES_OFFRE = ["formation", "atelier", "evenement"];

/**
 * Étapes successives d'un dépôt en conteneur, utilisées pour afficher la progression d'un dépôt.
 * @type {Array<string>}
 */
const ETAPES_DEPOT = ["demande", "validee", "deposee", "recuperee"];

/**
 * Filtres de statut des listes d'offres des salariés : `nom` est la clé de traduction affichée,
 * `valeur` le statut comparé (« tous » désactive le filtre). Utilisé par les pages formations, ateliers et événements.
 * @type {Array<{nom: string, valeur: string}>}
 */
const FILTRES_STATUT = [
    { nom: "commun.tous", valeur: "tous" },
    { nom: "statut.brouillon", valeur: "brouillon" },
    { nom: "statut.en_attente", valeur: "en_attente" },
    { nom: "statut.publie", valeur: "publie" },
    { nom: "statut.refuse", valeur: "refuse" },
    { nom: "statut.annule", valeur: "annule" },
    { nom: "statut.termine", valeur: "termine" },
];

/**
 * Formate une date en toutes lettres (ex. « 3 mars 2026 ») dans la langue choisie par l'utilisateur.
 * @param {string|Date} date - Date reçue de l'API (format ISO 8601) ou objet Date.
 * @returns {string} La date lisible.
 */
function formaterDate(date) {
    return new Date(date).toLocaleDateString(langueCourante(), { day: "numeric", month: "long", year: "numeric" });
}

/**
 * Formate une date avec le jour de la semaine et l'heure, dans la langue de l'utilisateur.
 * @param {string|Date} date - Date reçue de l'API (format ISO 8601) ou objet Date.
 * @returns {string} La date et l'heure lisibles.
 */
function formaterDateHeure(date) {
    return new Date(date).toLocaleString(langueCourante(), {
        weekday: "long", day: "numeric", month: "long", year: "numeric", hour: "2-digit", minute: "2-digit",
    });
}

/**
 * Formate un prix en euros ; un prix nul ou absent est affiché « Gratuit » (traduit).
 * @param {?number} prix - Montant en euros.
 * @returns {string} Le prix lisible.
 */
function formaterPrix(prix) {
    if (!prix) {
        return t("commun.gratuit");
    }
    return prix.toLocaleString(langueCourante(), { style: "currency", currency: "EUR" });
}

/**
 * Traduit un statut technique (ex. « en_attente ») grâce aux clés `statut.*` des fichiers de traduction.
 * @param {string} statut - Statut renvoyé par l'API.
 * @returns {string} Le libellé traduit.
 */
function formaterStatut(statut) {
    return t("statut." + statut);
}

/**
 * Extrait le message d'erreur d'une réponse de l'API (champ JSON `erreur`),
 * ou renvoie le message générique traduit si l'API n'en fournit pas.
 * @async
 * @param {Response} reponse - Réponse en échec renvoyée par appelerApi (api.js).
 * @returns {Promise<string>} Le message à afficher.
 */
async function messageErreur(reponse) {
    const resultat = await reponse.json();
    return resultat.erreur || t("commun.erreur");
}

/**
 * Convertit une date de l'API en valeur pour un champ `<input type="datetime-local">`
 * (« AAAA-MM-JJTHH:MM » à l'heure locale). Le décalage horaire est retiré avant toISOString,
 * sinon le champ afficherait l'heure UTC.
 * @param {?string} dateAPI - Date ISO 8601 renvoyée par l'API.
 * @returns {string} La valeur du champ, ou une chaîne vide si la date est absente.
 */
function versChampDate(dateAPI) {
    if (!dateAPI) {
        return "";
    }
    const date = new Date(dateAPI);
    const decalage = date.getTimezoneOffset() * 60000;
    return new Date(date - decalage).toISOString().slice(0, 16);
}

/**
 * Convertit la valeur d'un champ `datetime-local` (heure locale) en date ISO 8601 pour l'API.
 * @param {string} valeurChamp - Valeur saisie dans le champ.
 * @returns {?string} La date ISO, ou null si le champ est vide.
 */
function versDateAPI(valeurChamp) {
    if (!valeurChamp) {
        return null;
    }
    return new Date(valeurChamp).toISOString();
}

/**
 * Démarre un achat (formation payante, objet, campagne publicitaire…) : crée la commande
 * avec POST /api/commandes, puis redirige vers l'adresse de paiement renvoyée par l'API
 * (session Stripe Checkout, qui revient ensuite sur la page « paiement »).
 * @async
 * @param {string} type - Type de commande attendu par l'API (ex. « formation »).
 * @param {number} referenceId - Identifiant de l'élément acheté.
 * @param {Object} [details={}] - Champs supplémentaires de la commande
 *   (campagne publicitaire : cible_type, cible_id, montant).
 * @returns {Promise<string>} Une chaîne vide si la redirection est lancée, sinon le message d'erreur à afficher.
 */
async function demarrerAchat(type, referenceId, details = {}) {
    try {
        const reponse = await appelerApi("/commandes", {
            method: "POST",
            body: JSON.stringify({ type, reference_id: referenceId, ...details }),
        });
        if (!reponse.ok) {
            return await messageErreur(reponse);
        }
        window.location.href = (await reponse.json()).url_paiement;
        return "";
    } catch (erreur) {
        return t("commun.serveur_injoignable");
    }
}

/**
 * Côté maximal, en pixels, des photos envoyées (projets, annonces). Les photos sont réduites
 * dans le navigateur avant l'envoi : l'envoi est plus rapide, et les informations cachées
 * de la photo (position GPS, appareil) ne sont pas transmises.
 * @type {number}
 */
const COTE_MAX_PHOTO = 1600;

/**
 * Réduit une photo à COTE_MAX_PHOTO pixels au plus et la réencode en JPEG (qualité 0,85)
 * en la redessinant sur un canvas, ce qui supprime aussi ses métadonnées.
 * Les zones transparentes (PNG) sont remplies de blanc.
 * @async
 * @param {File} fichier - Image choisie par l'utilisateur.
 * @returns {Promise<Blob>} L'image JPEG réduite.
 */
async function reduirePhoto(fichier) {
    const image = await createImageBitmap(fichier);
    const echelle = Math.min(1, COTE_MAX_PHOTO / Math.max(image.width, image.height));
    const toile = document.createElement("canvas");
    toile.width = Math.round(image.width * echelle);
    toile.height = Math.round(image.height * echelle);
    const contexte = toile.getContext("2d");
    contexte.fillStyle = "#fff"; // fond blanc pour les PNG transparents
    contexte.fillRect(0, 0, toile.width, toile.height);
    contexte.drawImage(image, 0, 0, toile.width, toile.height);
    image.close();
    return new Promise((resolu, rejete) => {
        toile.toBlob((blob) => (blob ? resolu(blob) : rejete(new Error())), "image/jpeg", 0.85);
    });
}

/**
 * Projets potentiels d'une annonce (idées de réutilisation de l'objet), communs au filtre des annonces
 * et au formulaire « Mes annonces ». Mêmes valeurs que la contrainte CHECK de la migration 032.
 * @type {Array<string>}
 */
const PROJETS_POTENTIELS = ["meuble", "luminaire", "decoration", "rangement", "jardin", "mode", "jouets", "bricolage"];

/**
 * Charge les photos d'éléments pas encore publics : elles sont téléchargées avec le jeton
 * (une balise `<img>` ne peut pas l'envoyer), puis affichées depuis la mémoire du navigateur
 * (URL « blob: »). Une photo déjà demandée n'est pas rechargée ; les erreurs sont ignorées.
 * @param {string} chemin - Route API des photos, sans l'identifiant (ex. « /annonces/photos »).
 * @param {Array<number>} ids - Identifiants des photos à charger.
 * @param {Object<number, string>} urls - Objet réactif de la page (identifiant → adresse affichable), complété au fil des téléchargements.
 * @returns {void}
 */
function chargerPhotosPrivees(chemin, ids, urls) {
    for (const id of ids) {
        if (!id || urls[id] !== undefined) {
            continue;
        }
        urls[id] = "";
        appelerApi(`${chemin}/${id}`)
            .then((reponse) => (reponse.ok ? reponse.blob() : null))
            .then((blob) => {
                if (blob) {
                    urls[id] = URL.createObjectURL(blob);
                }
            })
            .catch(() => {});
    }
}

/**
 * Envoie des fichiers en POST sous forme de formulaire multipart. Contrairement à appelerApi (api.js),
 * aucun en-tête JSON n'est ajouté : le navigateur prépare lui-même l'en-tête multipart.
 * @async
 * @param {string} chemin - Route API (ex. « /annonces/12/photos »).
 * @param {FormData} formulaire - Fichiers et champs à envoyer.
 * @returns {Promise<Response>} La réponse de l'API (message d'erreur traduit, voir traduireReponse dans api.js).
 */
async function envoyerFormulaire(chemin, formulaire) {
    const reponse = await fetch(API_BASE_URL + chemin, {
        method: "POST",
        headers: { Authorization: localStorage.getItem("token") },
        body: formulaire,
    });
    return traduireReponse(reponse);
}
