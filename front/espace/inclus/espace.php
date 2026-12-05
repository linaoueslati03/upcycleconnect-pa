<?php
/**
 * Configuration commune des pages de l'espace membre (front/espace/).
 *
 * Incluse en tête de chaque page de l'espace. Elle active la gestion des erreurs PHP, déclare le menu
 * ($pages), les rôles autorisés de la page courante ($rolesAutorises) et les fichiers communs à charger
 * ($feuillesStyle, $scriptsEspace), lus ensuite par inclus/entete.php et inclus/navigation.php.
 */
require_once __DIR__ . "/../../inclus/erreurs.php";

/** @var string Rôle d'un particulier (compte créé à l'inscription). */
const PARTICULIER = "particulier";
/** @var string Rôle d'un professionnel (artisan, entreprise), compte créé à l'inscription. */
const PROFESSIONNEL = "professionnel";
/** @var string Rôle d'un salarié d'UpcycleConnect (formations, ateliers, événements, modération). */
const SALARIE = "salarie";

/**
 * Pages du menu de l'espace : fichier => [clé de traduction du libellé, icône, rôles autorisés].
 * Les rôles servent à la fois au filtrage du menu (inclus/navigation.php) et au contrôle d'accès de la page.
 *
 * @var array<string, array{0: string, 1: string, 2: string[]}>
 */
$pages = [
    "tableau-de-bord.php" => ["nav.accueil", "people-svgrepo-com.svg", [PARTICULIER, PROFESSIONNEL]],
    "planning.php"        => ["nav.mon_planning", "party-horn-svgrepo-com.svg", [PARTICULIER, SALARIE]],
    "annonces.php"        => ["nav.annonces", "book-svgrepo-com.svg", [PARTICULIER, PROFESSIONNEL]],
    "mes-annonces.php"    => ["nav.mes_annonces", "pencil-square-svgrepo-com.svg", [PARTICULIER, PROFESSIONNEL]],
    "depots.php"          => ["nav.depots", "book-svgrepo-com.svg", [PARTICULIER, SALARIE, PROFESSIONNEL]],
    "catalogue.php"       => ["nav.catalogue", "party-horn-svgrepo-com.svg", [PARTICULIER]],
    "evenements.php"      => ["nav.evenements", "party-horn-svgrepo-com.svg", [SALARIE]],
    "ateliers.php"        => ["nav.ateliers", "pencil-square-svgrepo-com.svg", [SALARIE]],
    "formations.php"      => ["nav.formations", "book-svgrepo-com.svg", [SALARIE]],
    "projets.php"         => ["nav.mes_projets", "pencil-square-svgrepo-com.svg", [PARTICULIER, PROFESSIONNEL]],
    "conseils.php"        => ["nav.conseils", "news-svgrepo-com.svg", [PARTICULIER, SALARIE]],
    // Le forum est une page publique (/forum) : l'entrée du menu y mène (voir forums.php)
    "forums.php"          => ["nav.forums", "message-square-shield-svgrepo-com.svg", [PARTICULIER, PROFESSIONNEL, SALARIE]],
    "moderation.php"      => ["nav.moderation", "validation-offres.svg", [SALARIE]],
    "score.php"           => ["nav.score", "news-svgrepo-com.svg", [PARTICULIER]],
    "contrats.php"        => ["nav.contrats", "news-svgrepo-com.svg", [PROFESSIONNEL]],
    "statistiques.php"    => ["nav.statistiques", "party-horn-svgrepo-com.svg", [PROFESSIONNEL]],
    "mon-compte.php"      => ["nav.mon_compte", "people-svgrepo-com.svg", [PARTICULIER, PROFESSIONNEL, SALARIE]],
];

/**
 * Pages accessibles sans entrée dans le menu : fichier => rôles autorisés.
 *
 * @var array<string, string[]>
 */
$pagesHorsMenu = [
    "paiement.php" => [PARTICULIER, PROFESSIONNEL],
];

// Rôles autorisés de la page en cours, transmis à exigerConnexion() par inclus/entete.php.
// Une page absente des deux tableaux provoque une erreur PHP, donc la page 500 (voir inclus/erreurs.php).
$pageCourante = basename($_SERVER["SCRIPT_NAME"]);
$rolesAutorises = $pages[$pageCourante][2] ?? $pagesHorsMenu[$pageCourante];

$liens = $pages;
$feuillesStyle = ["../assets/css/transition-pages.css", "../assets/css/espace.css"];
$scriptsEspace = ["js/outils.js"];
