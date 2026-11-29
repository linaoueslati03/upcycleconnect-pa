<?php
/**
 * Page de résultat d'une commande (achat d'annonce, inscription payante, abonnement, campagne).
 *
 * Page de retour de Stripe Checkout (paramètre ?commande=, et ?stripe=cancel en cas d'abandon) : tant que la
 * commande est en attente, la page interroge l'API toutes les trois secondes jusqu'à la confirmation du
 * paiement ; elle affiche ensuite le succès (avec la facture) ou l'annulation / l'expiration.
 * Hors menu : ses rôles sont déclarés dans $pagesHorsMenu (espace/inclus/espace.php).
 *
 * Rôles autorisés : particulier, professionnel.
 * Le contrôle du rôle dans le navigateur vient de espace/inclus/espace.php ; l'API vérifie aussi le rôle.
 *
 * @see js/paiement.js
 */
require "inclus/espace.php";
$titrePage = "paiement.titre";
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
                <h1>{{ $t('paiement.titre') }}</h1>
            </div>

            <p v-if="erreur" class="erreur">{{ erreur }}</p>

            <section v-if="commande" class="carte carte-paiement" :class="'paiement-' + commande.statut">

                <!-- Retour de Stripe après paiement : attente de la confirmation envoyée par le webhook -->
                <div v-if="commande.statut === 'en_attente' && retourStripe">
                    <p>{{ $t('paiement.confirmation_en_cours') }}</p>
                </div>

                <!-- En attente sans paiement : récapitulatif, payer (nouvelle session Stripe) ou annuler -->
                <template v-else-if="commande.statut === 'en_attente'">
                        <h2>{{ $t('paiement.recapitulatif') }}</h2>
                        <dl class="recapitulatif-paiement">
                            <dt>{{ $t('paiement.article') }}</dt>
                            <dd>{{ $t('paiement.type.' + commande.type) }} : {{ commande.libelle }}</dd>
                            <dt>{{ $t('paiement.montant') }}</dt>
                            <dd class="montant-paiement">{{ formaterPrix(commande.montant) }}</dd>
                        </dl>
                        <p class="discret">{{ $t('paiement.reserve.' + commande.type, { temps: tempsRestant }) }}</p>
                        <div class="form-buttons">
                            <button class="button-submit bouton-payer" :disabled="enCours" @click="payer">
                                {{ enCours ? $t('paiement.en_cours') : $t('paiement.payer', { montant: formaterPrix(commande.montant) }) }}
                            </button>
                            <button class="button-draft" :disabled="enCours" @click="annuler">
                                {{ $t('commun.annuler') }}
                            </button>
                        </div>
                </template>
                <!-- Payée -->
                <template v-else-if="commande.statut === 'payee'">
                    <div class="resultat-paiement">
                        <span class="pastille-resultat succes-paiement" aria-hidden="true">✓</span>
                        <h2>{{ $t('paiement.reussi_titre') }}</h2>
                        <p>{{ $t('paiement.reussi.' + commande.type, { libelle: commande.libelle }) }}</p>
                        <p class="discret">{{ commande.type === 'abonnement' || commande.type === 'publicite' ? $t('paiement.facture_contrat_disponibles') : $t('paiement.facture_disponible') }}</p>
                        <div class="form-buttons">
                            <button v-if="commande.facture_id" class="btn-primary" @click="ouvrirFacture">{{ $t('paiement.voir_facture') }}</button>
                            <a class="button-draft" href="mon-compte#mes-documents">{{ $t('compte.documents.titre') }}</a>
                            <a class="lien-action" :href="pageRetour">{{ $t('paiement.continuer.' + commande.type) }}</a>
                        </div>
                    </div>
                </template>

                <!-- Annulée ou expirée -->
                <template v-else>
                    <div class="resultat-paiement">
                        <span class="pastille-resultat" aria-hidden="true">✕</span>
                        <h2>{{ $t('paiement.' + commande.statut + '_titre') }}</h2>
                        <p>{{ $t('paiement.aucun_debit') }}</p>
                        <a class="btn-primary" :href="pageRetour">{{ $t('paiement.retour') }}</a>
                    </div>
                </template>

            </section>

        </main>
    </div>

    <script src="<?= ressource("js/paiement.js") ?>"></script>
</body>

</html>
