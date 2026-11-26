<?php
// Le forum est désormais une page publique, la même pour les visiteurs et les membres connectés :
// l'entrée « Forums » du menu des espaces (et les anciens liens) y mènent.
header("Location: /forum", true, 302);
exit;
