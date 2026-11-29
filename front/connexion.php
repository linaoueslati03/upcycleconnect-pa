<?php /**
 * Page de connexion (/connexion), publique. Le formulaire envoie l'adresse e-mail et le mot de passe
 * à POST /api/login ; en cas de succès, le jeton est gardé dans le navigateur et le membre arrive dans
 * l'espace de son rôle, ou revient sur la page publique d'où il venait (paramètre ?retour=). Un compte qui
 * doit changer son mot de passe est envoyé sur « Mon compte ». Le choix de la langue utilise GET /api/langues.
 * Script : assets/js/connexion.js.
 */ ?>
<?php require_once __DIR__ . "/inclus/ressource.php"; ?>

<!DOCTYPE html>
<html lang="fr">

<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">

    <title data-titre="connexion.titre">UpcycleConnect</title>

    <link rel="preconnect" href="https://fonts.googleapis.com">
    <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>

    <link
        rel="stylesheet"
        href="https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600&family=Merriweather:wght@400;700&family=Poppins:wght@500;600;700&display=swap"
    >

    <link rel="stylesheet" href="<?= ressource("assets/css/style.css") ?>">
    <link rel="stylesheet" href="<?= ressource("assets/css/connexion.css") ?>">

    <script src="<?= ressource("assets/js/config.js") ?>"></script>
    <script src="https://unpkg.com/vue@3.5.13/dist/vue.global.prod.js"></script>
    <script src="https://unpkg.com/vue-i18n@11.4.12/dist/vue-i18n.global.prod.js"></script>
    <script src="<?= ressource("assets/js/api.js") ?>"></script>
</head>

<body class="page-connexion">

    <div id="app" class="carte-connexion">

        <div class="panneau-logo">

            <img
                src="assets/img/LOGO-pa.png"
                alt="Logo UpcycleConnect"
            >

            <h2>UpcycleConnect</h2>

        </div>


        <div class="panneau-formulaire">

            <div class="choix-langue">

                <label for="langue">
                    {{ $t('commun.langue') }}
                </label>

                <select
                    id="langue"
                    :value="langueCourante()"
                    @change="changerLangue($event.target.value)"
                >

                    <option
                        v-for="l in langues"
                        :key="l.code"
                        :value="l.code"
                    >
                        {{ l.libelle }}
                    </option>

                </select>

            </div>


            <h1>{{ $t('connexion.titre') }}</h1>


            <!-- Formulaire de connexion -->
            <form @submit.prevent="seConnecter">

                <div class="form-group">

                    <input
                        type="email"
                        id="email"
                        v-model="email"
                        :placeholder="$t('commun.email')"
                        autocomplete="username"
                        required
                    >

                </div>


                <div class="form-group">

                    <input
                        type="password"
                        id="mot-de-passe"
                        v-model="motDePasse"
                        :placeholder="$t('commun.mot_de_passe')"
                        autocomplete="current-password"
                        required
                    >

                </div>


                <p
                    v-if="erreur"
                    class="erreur"
                >
                    {{ erreur }}
                </p>


                <button
                    type="submit"
                    class="button-submit"
                >
                    {{ $t('connexion.se_connecter') }}
                </button>

            </form>


            <p class="mot-de-passe-oublie">

                <button type="button" class="lien-action" :aria-expanded="aideMotDePasse" @click="aideMotDePasse = !aideMotDePasse">
                    {{ $t('connexion.mot_de_passe_oublie') }}
                </button>
            </p>
            <!-- Pas d'envoi d'e-mail : un administrateur attribue un mot de passe provisoire, à changer à la connexion -->
            <p v-if="aideMotDePasse" class="aide-mot-de-passe" role="status">
                {{ $t('connexion.aide_mot_de_passe') }}

            </p>


            <p class="lien-secondaire lien-inscription">

                {{ $t('connexion.pas_de_compte') }}

                <a :href="avecRetour('/inscription')">
                    {{ $t('connexion.creer_compte') }}
                </a>

            </p>

        </div>

    </div>


    <script src="<?= ressource("assets/js/connexion.js") ?>"></script>

</body>

</html>