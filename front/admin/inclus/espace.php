<?php
/**
 * Configuration commune des pages du back-office (front/admin/).
 *
 * Incluse en tête de chaque page du back-office. Elle active la gestion des erreurs PHP, réserve toutes
 * les pages au rôle administrateur, déclare le menu ($liens) et la feuille de style propre au back-office,
 * lus ensuite par inclus/entete.php et inclus/navigation.php.
 */
require_once __DIR__ . "/../../inclus/erreurs.php";

/** @var string[] Rôles autorisés sur toutes les pages du back-office. */
$rolesAutorises = ["administrateur"];

/**
 * Pages du menu du back-office : fichier => [clé de traduction du libellé, icône].
 * Pas de rôles par entrée : tout le menu est visible pour l'administrateur.
 *
 * @var array<string, array{0: string, 1: string}>
 */
$liens = [
    "tableau-de-bord.php" => ["nav.tableau_de_bord", "tableau-de-bord.svg"],
    "utilisateurs.php" => ["nav.utilisateurs", "people-svgrepo-com.svg"],
    "prestations.php"  => ["nav.prestations", "book-svgrepo-com.svg"],
    "categories.php"   => ["nav.categories", "pencil-square-svgrepo-com.svg"],
    "annonces.php"     => ["nav.annonces", "news-svgrepo-com.svg"],
    "conteneurs.php"   => ["nav.conteneurs", "box-conteneur.svg"],
    "validations.php"  => ["nav.validations", "validation-offres.svg"],
    "finances.php"     => ["nav.finances", "finances.svg"],
    "reporting.php"    => ["nav.reporting", "reporting.svg"],
    "documents.php"    => ["nav.documents", "documents.svg"],
    "notifications.php" => ["nav.notifications", "notifications.svg"],
    "plannings.php"    => ["nav.plannings", "party-horn-svgrepo-com.svg"],
    "moderation.php"   => ["nav.moderation", "message-square-shield-svgrepo-com.svg"],
    "langues.php"      => ["nav.langues", "news-svgrepo-com.svg"],
    "mon-compte.php"   => ["nav.mon_compte", "people-svgrepo-com.svg"],
];

$feuillesStyle = ["../assets/css/transition-pages.css", "../assets/css/admin.css"];
