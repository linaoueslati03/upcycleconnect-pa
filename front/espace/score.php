<?php
/**
 * Mon score : Upcycling Score du particulier.
 *
 * Score actuel, historique des points gagnés et barème des actions qui rapportent des points.
 *
 * Rôles autorisés : particulier.
 * Le contrôle du rôle dans le navigateur vient de espace/inclus/espace.php ; l'API vérifie aussi le rôle.
 * Données : GET /api/moi/score, GET /api/moi/score/historique, GET /api/score/bareme.
 *
 * @see js/score.js
 */
require "inclus/espace.php";
$titrePage = "nav.score";
?>
<!DOCTYPE html>
<html lang="fr">

<head>
    <?php include "../inclus/entete.php"; ?>
</head>

<body>
    <?php include "../inclus/navigation.php"; ?>

    <div id="app">
        <main>

            <div class="page-header">
                <h1>{{ $t('score.titre') }}</h1>
            </div>

            <p v-if="erreur" class="erreur">{{ erreur }}</p>

            <!-- Score, historique et barème -->
            <div class="deux-colonnes">

                <section class="carte">
                    <h2>{{ $t('score.historique') }}</h2>
                    <p v-if="historique.length === 0" class="discret">{{ $t('score.aucun_point') }}</p>
                    <ul class="liste-simple">
                        <li v-for="h in historique" :key="h.id">
                            <strong :class="h.delta >= 0 ? 'succes' : 'erreur'">{{ h.delta >= 0 ? "+" : "" }}{{ h.delta }}</strong>
                            {{ $t('score.motif.' + h.motif, h.motif) }}
                            <span class="discret"> · {{ formaterDate(h.date) }}</span>
                        </li>
                    </ul>
                </section>

                <div>
                    <div class="carte section">
                        <span class="discret">{{ $t('score.actuel') }}</span>
                        <p class="chiffre-cle">{{ $t('score.points', { nombre: score }) }}</p>
                    </div>

                    <!-- Impact écologique des dépôts récupérés par un professionnel -->
                    <div class="carte section">
                        <span class="discret">{{ $t('score.dechets_evites') }}</span>
                        <p class="chiffre-cle">{{ formaterKg(poidsKg) }} kg</p>
                        <span class="discret">{{ $t('score.co2_evite') }}</span>
                        <p class="chiffre-cle">{{ formaterKg(co2Kg) }} kg CO2e</p>
                        <p class="discret">{{ $t('score.impact_explication') }}</p>
                    </div>

                    <div class="carte">
                        <h3>{{ $t('score.comment_gagner') }}</h3>
                        <ul class="liste-simple">
                            <li v-for="regle in bareme" :key="regle.cle">
                                {{ $t(regle.cle) }} : <strong>+{{ regle.points }}</strong>
                            </li>
                        </ul>
                    </div>
                </div>

            </div>

        </main>
    </div>

    <script src="<?= ressource("js/score.js") ?>"></script>
</body>

</html>
