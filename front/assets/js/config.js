/**
 * @file Configuration commune du front, chargée avant tous les autres scripts
 * (par inclus/entete.php dans les espaces connectés, et directement par les pages publiques et la page d'erreur).
 * Regroupe les adresses (API, fichiers de traduction, pages) que les autres scripts utilisent.
 */

/**
 * Adresse de base de l'API Go, calculée à partir de l'adresse de la page, sans rien modifier
 * d'un environnement à l'autre :
 * - en HTTPS (serveur de production), la page et l'API passent par le même reverse proxy Nginx,
 *   qui renvoie « /api » vers l'API : on appelle donc « /api » sur la même origine que la page ;
 * - en HTTP (développement sur localhost), l'API est jointe directement sur son port 8081.
 * @type {string}
 */
const API_BASE_URL = location.protocol === "https:"
  ? "/api"
  : `${location.protocol}//${location.hostname}:8081/api`;
/**
 * Dossier des fichiers de traduction JSON (un fichier par code de langue, ex. fr.json).
 * @type {string}
 */
const LOCALES_URL = "/assets/locales";
/**
 * Langue utilisée quand aucune n'est choisie, et langue de secours si une clé manque.
 * @type {string}
 */
const LANGUE_PAR_DEFAUT = "fr";

/**
 * Page de connexion, vers laquelle on renvoie un visiteur non connecté ou dont la session a expiré.
 * Les adresses n'ont pas d'extension « .php » (réécriture d'URL : voir front/.htaccess).
 * Partagée avec la page d'erreur.
 * @type {string}
 */
const PAGE_CONNEXION = "/connexion";

/**
 * Page d'arrivée de chaque rôle après la connexion (clé : rôle renvoyé par /login).
 * @type {Object<string, string>}
 */
const ESPACES = {
    administrateur: "/admin/tableau-de-bord",
    salarie: "/espace/planning",
    particulier: "/espace/tableau-de-bord",
    professionnel: "/espace/tableau-de-bord",
};
