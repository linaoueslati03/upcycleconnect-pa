<?php
/**
 * Redirection vers le forum public.
 *
 * Le forum est désormais une page publique, la même pour les visiteurs et les membres connectés :
 * l'entrée « Forums » du menu des espaces (et les anciens liens) y mènent. Le fichier n'inclut pas
 * inclus/espace.php : il ne fait que rediriger (302) vers /forum, sans contrôle de rôle.
 *
 * @see ../forum.php
 */
header("Location: /forum", true, 302);
exit;
