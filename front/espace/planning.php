<?php
/**
 * Mon planning : vue par semaine des séances du membre connecté.
 *
 * Particulier : formations, ateliers et événements auxquels il est inscrit (GET /api/moi/planning).
 * Salarié : ateliers et événements qu'il anime (GET /api/salaries/planning).
 * Un clic sur une séance ouvre sa fiche de détail (composant <fiche-offre>), avec « Modifier » pour le salarié.
 * Choix de la semaine et de l'année, navigation semaine précédente / suivante.
 *
 * Rôles autorisés : particulier, salarié.
 * Le contrôle du rôle dans le navigateur vient de espace/inclus/espace.php ; l'API vérifie aussi le rôle.
 *
 * @see js/planning.js
 */
require "inclus/espace.php";
$titrePage = "nav.mon_planning";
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

            <div class="planning-header">
                <h1>{{ $t('nav.mon_planning') }}</h1>
                <a v-if="roleConnecte() === 'particulier'" class="btn-primary" href="catalogue">{{ $t('planning.voir_catalogue') }}</a>

                <div class="planning-filtres">
                    <div>
                        <label for="semaine">{{ $t('salaries.planning.semaine') }}</label>
                        <select id="semaine" v-model="semaineSelectionnee">
                            <option v-for="semaine in semaines" :key="semaine.numero" :value="semaine.numero">
                                {{ $t('salaries.planning.semaine_du', { date: formaterJourMois(semaine.date) }) }}
                            </option>
                        </select>
                    </div>

                    <div>
                        <label for="annee">{{ $t('salaries.planning.annee') }}</label>
                        <select id="annee" v-model="anneeSelectionnee">
                            <option v-for="annee in annees" :key="annee" :value="annee">{{ annee }}</option>
                        </select>
                    </div>
                </div>
            </div>

            <!-- Navigation entre les semaines -->
            <div class="semaine-titre">
                <button @click="semainePrecedente">←</button>
                <h2>{{ $t('salaries.planning.semaine_du', { date: formaterJourMois(debutSemaine) }) }}</h2>
                <button @click="semaineSuivante">→</button>
            </div>

            <p v-if="erreur" class="erreur">{{ erreur }}</p>
            <p v-if="!erreur && roleConnecte() === 'particulier' && entrees.length === 0" class="discret">
                {{ $t('planning.aucune_inscription') }}
            </p>

            <!-- Les sept jours de la semaine et leurs séances -->
            <div class="planning">
                <div class="jour" v-for="(jour, index) in jours" :key="jour">
                    <h3>{{ $t(jour) }}</h3>
                    <div class="evenements">
                        <template v-for="e in entreesDuJour(index)" :key="e.type + (e.id || e.inscription_id)">
                            <!-- Un clic sur la séance ouvre sa fiche de détail -->
                            <button type="button" class="evenement" @click="ouvrirFiche(e)">
                                <span class="evenement-titre">{{ e.titre }}</span>
                                <span v-if="roleConnecte() === 'salarie'" class="evenement-heure">{{ formaterHeure(e.date_debut) }} · {{ formaterStatut(e.statut) }}</span>
                                <span v-else class="evenement-heure">{{ formaterHeure(e.date_debut) }}<template v-if="e.lieu"> · {{ e.lieu }}</template></span>
                            </button>
                        </template>
                    </div>
                </div>
            </div>

            <!-- Fenêtre de détail de la séance cliquée (composant commun assets/js/fiche-offre.js) -->
            <fiche-offre :offre="ficheOuverte" @fermer="ficheOuverte = null">
                <a v-if="ficheOuverte && roleConnecte() === 'salarie'" class="btn-primary"
                    :href="(ficheOuverte.type === 'atelier' ? 'ateliers' : 'evenements') + '?modifier=' + ficheOuverte.id">{{ $t('commun.modifier') }}</a>
            </fiche-offre>

        </main>
    </div>

    <script src="<?= ressource("js/planning.js") ?>"></script>
</body>

</html>
