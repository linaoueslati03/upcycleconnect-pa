const API_BASE_URL = `${location.protocol}//${location.hostname}:8081/api`;
const LOCALES_URL = "/assets/locales";
const LANGUE_PAR_DEFAUT = "fr";

// Adresses des pages (sans « .php » : voir front/.htaccess). Partagées avec la page d'erreur.
const PAGE_CONNEXION = "/connexion";

const ESPACES = {
    administrateur: "/admin/tableau-de-bord",
    salarie: "/espace/planning",
    particulier: "/espace/tableau-de-bord",
    professionnel: "/espace/tableau-de-bord",
};
