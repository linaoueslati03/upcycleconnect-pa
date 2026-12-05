/**
 * @file Socle JavaScript commun à toutes les pages qui utilisent Vue (pages publiques, espaces connectés, administration).
 * Chargé après config.js, Vue 3 et vue-i18n (inclus/entete.php, ou directement par les pages publiques).
 *
 * Il fournit :
 * - la session côté navigateur (jeton, identifiant, rôle et langue gardés dans localStorage) ;
 * - {@link appelerApi}, la seule fonction par laquelle les scripts appellent l'API Go (ajoute le jeton,
 *   renvoie vers la connexion si la session a expiré) ;
 * - les traductions (instance vue-i18n {@link i18n}, fonction {@link t}, fichiers JSON mis en cache) ;
 * - {@link demarrerApp}, qui crée et monte l'application Vue de la page avec les propriétés globales communes ;
 * - le contrôle d'accès des pages ({@link exigerConnexion}) et la déconnexion.
 *
 * Routes API appelées ici : GET /api/langues, PUT /api/moi/langue, POST /api/logout
 * (et toute route passée à appelerApi par les autres scripts).
 */

/**
 * Rôle de l'utilisateur connecté, tel que renvoyé par /login et gardé dans le navigateur.
 * Sert seulement à adapter l'affichage : les droits réels sont vérifiés par l'API à chaque requête.
 * @returns {?string} « administrateur », « salarie », « particulier », « professionnel », ou null si personne n'est connecté.
 */
function roleConnecte() {
    return localStorage.getItem("role");
}

/**
 * Prépare le menu latéral de la page.
 * Cache les entrées dont l'attribut data-roles ne contient pas le rôle connecté, marque le lien de la page
 * courante comme actif (classe « actif » et aria-current pour les lecteurs d'écran) et fait pointer le logo
 * vers la première entrée visible du menu.
 */
function afficherMenuDuRole() {
    const role = roleConnecte();
    const elements = document.querySelectorAll("aside li[data-roles]:not([data-roles=''])");
    elements.forEach((element) => {
        element.hidden = !element.dataset.roles.split(" ").includes(role);
    });

    // Adresses sans « .php » (réécriture d'URL) : on compare les noms de page sans l'extension
    const pageCourante = location.pathname.split("/").pop().replace(/\.php$/, "");
    document.querySelectorAll("aside a.nav-button").forEach((lien) => {
        const actif = lien.getAttribute("href").replace(/\.php$/, "") === pageCourante;
        lien.classList.toggle("actif", actif);
        if (actif) {
            lien.setAttribute("aria-current", "page");
        }
    });

    const premierLien = document.querySelector("aside li:not([hidden]) a");
    const logo = document.getElementById("toggle-button");
    if (premierLien && logo) {
        logo.href = premierLien.getAttribute("href");
    }
}

/**
 * Efface la session gardée dans le navigateur (jeton, identifiant, rôle, obligation de changer de mot de passe).
 * La langue choisie est volontairement conservée.
 */
function oublierConnexion() {
    localStorage.removeItem("token");
    localStorage.removeItem("user_id");
    localStorage.removeItem("role");
    localStorage.removeItem("changer_mot_de_passe");
}

/**
 * Garde la session dans le navigateur après un /login réussi (page de connexion ou fin d'inscription).
 * @param {Object} resultat - Réponse JSON de POST /api/login.
 * @param {string} resultat.token - Jeton de session, renvoyé ensuite dans l'en-tête Authorization.
 * @param {number} resultat.id - Identifiant de l'utilisateur.
 * @param {string} resultat.role - Rôle de l'utilisateur.
 * @param {string} [resultat.langue] - Langue enregistrée dans son compte, si elle existe.
 * @param {boolean} [resultat.doit_changer_mot_de_passe] - Vrai pour un compte créé avec un mot de passe provisoire.
 */
function enregistrerConnexion(resultat) {
    localStorage.setItem("token", resultat.token);
    localStorage.setItem("user_id", resultat.id);
    localStorage.setItem("role", resultat.role);
    if (resultat.langue) {
        localStorage.setItem("langue", resultat.langue);
    }
    if (resultat.doit_changer_mot_de_passe) {
        localStorage.setItem("changer_mot_de_passe", "1");
    }
}

/**
 * Page où revenir après la connexion ou l'inscription (ex. ?retour=/forum?sujet=12).
 * Seule une adresse de ce site est acceptée (un chemin qui commence par une seule « / », sans « // » ni « /\ »),
 * pour qu'un lien piégé ne puisse pas renvoyer vers un autre site (redirection ouverte).
 * @returns {string} Le chemin de retour, ou une chaîne vide s'il est absent ou refusé.
 */
function adresseDeRetour() {
    const retour = new URLSearchParams(window.location.search).get("retour") || "";
    return /^\/(?![\/\\])/.test(retour) ? retour : "";
}

/**
 * Ajoute le paramètre « retour » de la page actuelle à une adresse, pour le transmettre d'une page à l'autre
 * (lien connexion vers inscription et inverse). Exposée aux gabarits Vue par {@link demarrerApp}.
 * @param {string} adresse - Adresse de destination, avec ou sans paramètres.
 * @returns {string} L'adresse complétée, ou inchangée s'il n'y a pas de retour valide.
 */
function avecRetour(adresse) {
    const retour = adresseDeRetour();
    if (!retour) {
        return adresse;
    }
    return adresse + (adresse.includes("?") ? "&" : "?") + "retour=" + encodeURIComponent(retour);
}

/**
 * Page « Mon compte » adaptée au rôle connecté (administration ou espace utilisateur).
 * @returns {string} Chemin de la page.
 */
function pageMonCompte() {
    return roleConnecte() === "administrateur" ? "/admin/mon-compte" : "/espace/mon-compte";
}

/**
 * Indique si l'utilisateur doit encore remplacer son mot de passe provisoire.
 * @returns {boolean}
 */
function doitChangerMotDePasse() {
    return localStorage.getItem("changer_mot_de_passe") === "1";
}

/**
 * Langue d'affichage choisie dans ce navigateur, ou la langue par défaut.
 * @returns {string} Code de langue (ex. « fr »).
 */
function langueCourante() {
    return localStorage.getItem("langue") || LANGUE_PAR_DEFAUT;
}

/**
 * Enregistre la langue dans le navigateur puis recharge la page pour l'afficher entièrement dans cette langue.
 * @param {string} code - Code de la nouvelle langue.
 */
function changerLangue(code) {
    localStorage.setItem("langue", code);
    window.location.reload();
}

/**
 * Instance vue-i18n partagée par toute la page (API Composition, d'où legacy: false).
 * Les messages sont chargés plus tard par {@link chargerTraductions} ; une clé absente dans la langue choisie
 * est cherchée dans la langue par défaut, sans avertissement dans la console.
 * @type {Object}
 */
const i18n = VueI18n.createI18n({
    legacy: false,
    locale: langueCourante(),
    fallbackLocale: LANGUE_PAR_DEFAUT,
    messages: {},
    missingWarn: false,
    fallbackWarn: false,
});

/**
 * Fonction de traduction utilisable hors des gabarits Vue (scripts, messages d'erreur).
 * @type {function(string, Object=): string}
 */
const { t } = i18n.global;

/**
 * Textes de l'API à traduire, par code de langue : messages d'erreur (section « erreurs_api » des fichiers
 * JSON) et notifications (section « notifications_api »). Ils sont gardés à part : leurs clés sont les
 * textes français eux-mêmes, avec des espaces et de la ponctuation, et ne passent donc pas par vue-i18n
 * (voir {@link traduireTexteApi}).
 * @type {Object<string, {erreurs_api: Object<string, string>, notifications_api: Object<string, string>}>}
 */
const textesApi = {};

/**
 * Donne les messages d'une langue à vue-i18n et garde à part la traduction des textes de l'API.
 * @param {string} code - Code de la langue.
 * @param {Object} messages - Contenu du fichier JSON de la langue.
 */
function enregistrerMessages(code, messages) {
    i18n.global.setLocaleMessage(code, messages);
    textesApi[code] = {
        erreurs_api: messages.erreurs_api || {},
        notifications_api: messages.notifications_api || {},
    };
}

/**
 * Traduit un texte de l'API (toujours rédigé en français) dans la langue de l'utilisateur.
 * Les parties variables sont mises de côté pour trouver la traduction, puis remises à leur place :
 * le motif d'un refus (après « Motif : ») devient {m}, chaque titre entre guillemets « … » devient {t}
 * et chaque nombre devient {n}. Exemple : « Ton annonce « Chaise » a été refusée. Motif : photo floue »
 * est cherché sous « Ton annonce « {t} » a été refusée. Motif : {m} ». Un texte sans traduction est
 * renvoyé tel quel.
 * @param {string} section - « erreurs_api » ou « notifications_api ».
 * @param {string} texte - Texte renvoyé par l'API.
 * @returns {string} Le texte traduit.
 */
function traduireTexteApi(section, texte) {
    if (!texte) {
        return texte;
    }
    const variables = { m: [], t: [], n: [] };
    let cle = texte.replace(/Motif : (.*)$/s, (tout, motif) => {
        variables.m.push(motif);
        return "Motif : {m}";
    });
    cle = cle.replace(/« ([^»]*) »/g, (tout, titre) => {
        variables.t.push(titre);
        return "« {t} »";
    });
    cle = cle.replace(/\d+/g, (nombre) => {
        variables.n.push(nombre);
        return "{n}";
    });
    const traduction = ((textesApi[langueCourante()] || {})[section] || {})[cle];
    if (!traduction) {
        return texte;
    }
    return traduction.replace(/\{([mtn])\}/g, (tout, type) => variables[type].shift() ?? "");
}

/**
 * Traduit un message d'erreur renvoyé par l'API (voir {@link traduireTexteApi}).
 * @param {string} message - Message de l'API, ex. « 4 photos au plus par annonce ».
 * @returns {string} Le message traduit, ex. « 4 photos at most per listing ».
 */
function traduireErreurApi(message) {
    return traduireTexteApi("erreurs_api", message);
}

/**
 * Lit les traductions d'une langue gardées dans localStorage lors d'une visite précédente.
 * @param {string} code - Code de la langue.
 * @returns {?Object} Les messages, ou null s'ils sont absents ou illisibles.
 */
function traductionsEnCache(code) {
    try {
        return JSON.parse(localStorage.getItem(`traductions_${code}`));
    } catch (erreur) {
        return null;
    }
}

/**
 * Télécharge le fichier de traduction d'une langue, le donne à vue-i18n et le garde en cache.
 * « no-cache » oblige le navigateur à vérifier auprès du serveur qu'il a la dernière version.
 * Un cache plein (localStorage) est ignoré sans bloquer l'affichage.
 * @async
 * @param {string} code - Code de la langue.
 * @returns {Promise<boolean>} Vrai si les messages ont été chargés.
 */
async function telechargerMessages(code) {
    try {
        const reponse = await fetch(`${LOCALES_URL}/${code}.json`, { cache: "no-cache" });
        if (!reponse.ok) {
            return false;
        }
        const messages = await reponse.json();
        enregistrerMessages(code, messages);
        try {
            localStorage.setItem(`traductions_${code}`, JSON.stringify(messages));
        } catch (erreur) {
        }
        return true;
    } catch (erreur) {
        return false;
    }
}

/**
 * Charge les messages d'une langue.
 * Les traductions déjà connues sont utilisées tout de suite (la page s'affiche sans attendre le réseau),
 * puis rafraîchies en arrière-plan : une traduction modifiée apparaît dès qu'elle est téléchargée.
 * Sans cache, on attend le téléchargement.
 * @async
 * @param {string} code - Code de la langue.
 * @returns {Promise<void>}
 */
async function chargerMessages(code) {
    const enCache = traductionsEnCache(code);
    if (enCache) {
        enregistrerMessages(code, enCache);
        telechargerMessages(code).then((misAJour) => {
            if (misAJour) {
                traduireElementsStatiques();
            }
        });
        return;
    }
    await telechargerMessages(code);
}

/**
 * Charge la langue par défaut (secours) et la langue choisie, puis traduit les éléments hors de Vue.
 * @async
 * @returns {Promise<void>}
 */
async function chargerTraductions() {
    const codes = new Set([LANGUE_PAR_DEFAUT, langueCourante()]);
    await Promise.all([...codes].map(chargerMessages));
    traduireElementsStatiques();
}

/**
 * Traduit les éléments du HTML qui ne sont pas gérés par Vue (menu, en-tête, titre de l'onglet) :
 * texte des éléments [data-t], texte alternatif des images [data-t-alt], et titre de la page
 * (balise title[data-titre]). Met aussi à jour l'attribut lang de la page.
 */
function traduireElementsStatiques() {
    document.documentElement.lang = langueCourante();
    document.querySelectorAll("[data-t]").forEach((element) => {
        element.textContent = t(element.dataset.t);
    });
    document.querySelectorAll("[data-t-alt]").forEach((element) => {
        element.alt = t(element.dataset.tAlt);
    });
    const titre = document.querySelector("title[data-titre]");
    if (titre) {
        document.title = `${t(titre.dataset.titre)} — UpcycleConnect`;
    }
}

/**
 * Remplit le sélecteur de langue (#selecteur-langue) avec les langues actives renvoyées par
 * GET /api/langues, puis l'affiche. Si l'API ne répond pas, le sélecteur reste caché.
 * @async
 * @returns {Promise<void>}
 */
async function preparerSelecteurLangue() {
    const selecteur = document.getElementById("selecteur-langue");
    if (!selecteur) {
        return;
    }

    try {
        const reponse = await fetch(`${API_BASE_URL}/langues`);
        if (!reponse.ok) {
            return;
        }
        const langues = await reponse.json();
        selecteur.replaceChildren(...langues.map((langue) => new Option(langue.libelle, langue.code)));
        selecteur.value = langueCourante();
        selecteur.setAttribute("aria-label", t("commun.langue"));
        selecteur.addEventListener("change", () => choisirLangue(selecteur.value));
        selecteur.hidden = false;
    } catch (erreur) {
    }
}

/**
 * Change de langue. Si l'utilisateur est connecté, la langue est aussi enregistrée dans son compte
 * (PUT /api/moi/langue) pour être retrouvée à la prochaine connexion, sur n'importe quel appareil.
 * @async
 * @param {string} code - Code de la langue choisie.
 * @returns {Promise<void>}
 */
async function choisirLangue(code) {
    if (localStorage.getItem("token")) {
        await appelerApi("/moi/langue", { method: "PUT", body: JSON.stringify({ code }) });
    }
    changerLangue(code);
}

/**
 * Point d'entrée de chaque page Vue : prépare le menu, charge les traductions, puis crée et monte
 * l'application sur l'élément #app.
 *
 * Propriétés globales ajoutées pour tous les gabarits : langueCourante, roleConnecte, avecRetour, lienTutoriel,
 * ainsi que les composants <fenetre-modale> et <fiche-offre> si fenetre-modale.js et fiche-offre.js sont chargés. Les modules facultatifs
 * (tutoriel.js, notifications-site.js) sont détectés avec typeof, ce qui permet d'utiliser api.js sur des
 * pages qui ne les chargent pas. La classe « app-prete » est ajoutée sur body une fois l'application montée,
 * pour signaler que la page est prête (aucune feuille de style ne s'en sert pour l'instant).
 * @async
 * @param {Object} options - Options de l'application Vue (data, computed, methods, mounted…).
 * @returns {Promise<void>}
 */
async function demarrerApp(options) {
    afficherMenuDuRole();
    await chargerTraductions();
    preparerSelecteurLangue();
    const app = Vue.createApp(options);
    app.use(i18n);
    app.config.globalProperties.langueCourante = langueCourante;
    app.config.globalProperties.roleConnecte = roleConnecte;
    app.config.globalProperties.avecRetour = avecRetour;
    if (typeof FenetreModale !== "undefined") {
        app.component("fenetre-modale", FenetreModale);
    }
    if (typeof FicheOffre !== "undefined") {
        app.component("fiche-offre", FicheOffre);
    }
    app.config.globalProperties.lienTutoriel = () => (typeof lienTutoriel === "function" ? lienTutoriel() : "");
    app.mount("#app");
    document.body.classList.add("app-prete");
    if (typeof lancerTutorielSiBesoin === "function") {
        lancerTutorielSiBesoin();
    }
    if (typeof clocheNotifications !== "undefined") {
        clocheNotifications.demarrer();
    }
}

/**
 * Renvoie une version différée d'une fonction (anti-rebond), pour la recherche au fil de la frappe :
 * la fonction n'est appelée qu'une fois que l'utilisateur a cessé de taper pendant « delai » millisecondes,
 * ce qui évite une requête par touche.
 * @param {Function} fonction - Fonction à différer.
 * @param {number} [delai=300] - Délai d'attente en millisecondes.
 * @returns {Function} La fonction différée, qui reçoit les mêmes paramètres.
 */
function differer(fonction, delai = 300) {
    let minuteur;
    return (...parametres) => {
        clearTimeout(minuteur);
        minuteur = setTimeout(() => fonction(...parametres), delai);
    };
}

/**
 * Ouvre ou télécharge un PDF archivé (facture, contrat, document).
 * L'API exige le jeton dans l'en-tête, un simple lien <a href> ne suffit donc pas : on récupère le fichier
 * avec le jeton, puis on l'ouvre dans un onglet ou on le télécharge. L'onglet est ouvert tout de suite
 * (pendant le clic) pour ne pas être bloqué par le navigateur. L'adresse temporaire du fichier est libérée
 * après une minute.
 * @async
 * @param {string} chemin - Route de l'API qui renvoie le PDF (sans le préfixe /api).
 * @param {Object} [options]
 * @param {string} [options.nomFichier="document.pdf"] - Nom proposé lors du téléchargement.
 * @param {boolean} [options.telecharger=false] - Vrai pour télécharger, faux pour ouvrir dans un onglet.
 * @returns {Promise<void>}
 * @throws {Error} Avec le message d'erreur de l'API si le fichier n'a pas pu être récupéré.
 */
async function recupererPdf(chemin, { nomFichier = "document.pdf", telecharger = false } = {}) {
    const onglet = telecharger ? null : window.open("", "_blank");
    try {
        const reponse = await appelerApi(chemin);
        if (!reponse.ok) {
            let message = t("commun.erreur");
            try {
                message = (await reponse.json()).erreur || message;
            } catch (erreur) {
            }
            throw new Error(message);
        }
        const adresse = URL.createObjectURL(new Blob([await reponse.blob()], { type: "application/pdf" }));
        if (onglet) {
            onglet.location.href = adresse;
        } else {
            const lien = Object.assign(document.createElement("a"), { href: adresse, download: nomFichier });
            document.body.append(lien);
            lien.click();
            lien.remove();
        }
        setTimeout(() => URL.revokeObjectURL(adresse), 60000);
    } catch (erreur) {
        onglet?.close();
        throw erreur;
    }
}

/**
 * Appelle l'API Go ; tous les scripts du front passent par cette fonction.
 * Ajoute l'en-tête Content-Type JSON et, si l'utilisateur est connecté, son jeton dans l'en-tête Authorization.
 * Si l'API répond 401 alors qu'un jeton était envoyé (session expirée ou révoquée), la session locale est
 * effacée et l'utilisateur renvoyé vers la page de connexion. Le message d'une réponse en erreur est traduit
 * (voir {@link traduireErreurApi}).
 * Attention : les en-têtes éventuellement passés dans options.headers sont remplacés par ceux-ci.
 * @async
 * @param {string} chemin - Route de l'API sans le préfixe /api (ex. « /annonces »).
 * @param {Object} [options={}] - Options de fetch (method, body déjà converti en JSON…).
 * @returns {Promise<Response>} La réponse brute : l'appelant vérifie reponse.ok et lit le JSON.
 */
async function appelerApi(chemin, options = {}) {
    const entetes = { "Content-Type": "application/json" };
    const token = localStorage.getItem("token");
    if (token) {
        entetes.Authorization = token;
    }

    const reponse = await fetch(API_BASE_URL + chemin, { ...options, headers: entetes });

    if (reponse.status === 401 && token) {
        oublierConnexion();
        window.location.href = PAGE_CONNEXION;
    }
    return traduireReponse(reponse);
}

/**
 * Si la réponse est une erreur, traduit son message {"erreur": "..."} dans la langue de l'utilisateur,
 * pour que toutes les pages affichent l'erreur traduite sans rien changer de leur côté.
 * Le corps d'une réponse ne se lit qu'une fois : on renvoie donc une nouvelle réponse identique,
 * avec le message traduit.
 * @async
 * @param {Response} reponse - Réponse de l'API.
 * @returns {Promise<Response>} La même réponse, ou une copie dont le message d'erreur est traduit.
 */
async function traduireReponse(reponse) {
    if (reponse.ok || !(reponse.headers.get("Content-Type") || "").includes("application/json")) {
        return reponse;
    }
    const donnees = await reponse.json().catch(() => null);
    if (donnees && typeof donnees.erreur === "string") {
        donnees.erreur = traduireErreurApi(donnees.erreur);
    }
    return new Response(JSON.stringify(donnees), {
        status: reponse.status,
        statusText: reponse.statusText,
        headers: reponse.headers,
    });
}

/**
 * Contrôle d'accès d'une page, appelé en tête de page (inclus/entete.php) avec les rôles autorisés.
 * Renvoie vers la connexion si personne n'est connecté, vers la page « Accès refusé » (403) si le rôle
 * ne convient pas, et vers « Mon compte » tant qu'un mot de passe provisoire n'a pas été changé.
 * Ce contrôle ne sert qu'au confort de navigation : l'API vérifie elle-même les droits de chaque requête.
 * @param {...string} roles - Rôles autorisés à voir la page.
 */
function exigerConnexion(...roles) {
    if (!localStorage.getItem("token")) {
        window.location.href = PAGE_CONNEXION;
        return;
    }
    // Connecté, mais la page est réservée à un autre rôle : page « Accès refusé »
    if (!roles.includes(roleConnecte())) {
        window.location.replace("/erreur?code=403");
        return;
    }
    if (doitChangerMotDePasse() && window.location.pathname !== pageMonCompte()) {
        window.location.href = pageMonCompte();
    }
}

/**
 * Déconnecte l'utilisateur : invalide le jeton côté serveur (POST /api/logout, erreur réseau ignorée),
 * détache l'appareil de OneSignal si ce module est chargé, efface la session locale et renvoie vers la connexion.
 * @async
 * @returns {Promise<void>}
 */
async function deconnecter() {
    try {
        await appelerApi("/logout", { method: "POST" });
    } catch (erreur) {
    }
    if (typeof deconnecterOneSignal === "function") {
        deconnecterOneSignal();
    }
    oublierConnexion();
    window.location.href = PAGE_CONNEXION;
}