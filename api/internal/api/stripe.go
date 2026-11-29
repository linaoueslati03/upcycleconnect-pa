package api

import (
    "database/sql"
    "encoding/json"
    "errors"
    "fmt"
    "io"
    "math"
    "net/http"
    "os"
    "strconv"
    "strings"

    "github.com/stripe/stripe-go/v82/webhook"
)

// stripeSessionWebhook contient les champs utiles d'une session Checkout reçue dans un
// événement du webhook. AmountTotal est en centimes ; PaymentIntent est gardé brut car son
// format varie (voir [paymentIntentID]).
type stripeSessionWebhook struct {
    ID               string            `json:"id"`
    ClientReferenceID string            `json:"client_reference_id"`
    PaymentStatus     string            `json:"payment_status"`
    AmountTotal       int64             `json:"amount_total"`
    Currency          string            `json:"currency"`
    Metadata          map[string]string  `json:"metadata"`
    PaymentIntent     json.RawMessage   `json:"payment_intent"`
}

// paymentIntentID renvoie l'identifiant du PaymentIntent (le paiement Stripe proprement
// dit) contenu dans la session, ou "" s'il est absent. Selon la requête, Stripe envoie ce
// champ soit comme un simple identifiant, soit comme un objet complet : les deux formes
// sont acceptées.
func paymentIntentID(raw json.RawMessage) string {
    if len(raw) == 0 || string(raw) == "null" {
        return ""
    }

    var id string

    // Stripe peut renvoyer l'ID directement.
    if err := json.Unmarshal(raw, &id); err == nil {
        return id
    }

    // Stripe peut aussi renvoyer un objet.
    var objet struct {
        ID string `json:"id"`
    }

    if err := json.Unmarshal(raw, &objet); err == nil {
        return objet.ID
    }

    return ""
}

// idCommandeStripe retrouve l'identifiant de la commande UpcycleConnect à partir de la
// session Stripe : d'abord dans les métadonnées commande_id, sinon dans
// client_reference_id (les deux sont renseignés par urlPaiement).
func idCommandeStripe(session stripeSessionWebhook) (int, error) {
    id := session.Metadata["commande_id"]

    if id == "" {
        id = session.ClientReferenceID
    }

    if id == "" {
        return 0, errors.New("ID de commande manquant")
    }

    return strconv.Atoi(id)
}

// gererWebhookStripe traite POST /api/stripe/webhook, appelée par les serveurs de Stripe et
// non par le front : aucune session utilisateur n'est demandée. La sécurité repose sur la
// signature de l'en-tête Stripe-Signature, vérifiée avec STRIPE_WEBHOOK_SECRET ; un appel
// non signé par Stripe est refusé (400).
//
// Événements traités :
//
//   - checkout.session.completed et checkout.session.async_payment_succeeded : si la
//     session est payée et que le montant (en centimes) et la devise (EUR) correspondent à
//     la commande, celle-ci est confirmée (voir confirmerCommande) ;
//   - checkout.session.expired : la commande expire et ses réservations sont libérées ;
//   - checkout.session.async_payment_failed : la commande est annulée.
//
// Les autres événements sont ignorés. La réponse 200 indique à Stripe que l'événement est
// traité ; en cas d'erreur (code 4xx ou 5xx), Stripe renvoie l'événement plus tard.
func (s *Serveur) gererWebhookStripe(
    w http.ResponseWriter,
    r *http.Request,
) {
    secretWebhook := strings.TrimSpace(
        os.Getenv("STRIPE_WEBHOOK_SECRET"),
    )

    if secretWebhook == "" {
        http.Error(
            w,
            "STRIPE_WEBHOOK_SECRET non configurée",
            http.StatusInternalServerError,
        )
        return
    }

    // Limite la taille du corps reçu.
    r.Body = http.MaxBytesReader(w, r.Body, 65536)

    body, err := io.ReadAll(r.Body)

    if err != nil {
        http.Error(
            w,
            "corps webhook invalide",
            http.StatusBadRequest,
        )
        return
    }

    // Vérification cryptographique de la signature.
    event, err := webhook.ConstructEventWithOptions(
        body,
        r.Header.Get("Stripe-Signature"),
        secretWebhook,
        webhook.ConstructEventOptions{
            IgnoreAPIVersionMismatch: true,
        },
    )

    if err != nil {
        http.Error(
            w,
            "signature Stripe invalide",
            http.StatusBadRequest,
        )
        return
    }

    if event.Data == nil {
        w.WriteHeader(http.StatusOK)
        return
    }

    var sessionStripe stripeSessionWebhook

    if err := json.Unmarshal(
        event.Data.Raw,
        &sessionStripe,
    ); err != nil {
        http.Error(
            w,
            "session Stripe invalide",
            http.StatusBadRequest,
        )
        return
    }

    commandeID, err := idCommandeStripe(sessionStripe)

    // Un événement d'un autre type, sans commande, est accusé (200) pour que Stripe ne le
    // renvoie pas en boucle ; seuls les événements de session Checkout exigent une commande.
    if (err != nil || commandeID <= 0) && !strings.HasPrefix(string(event.Type), "checkout.session.") {
        w.WriteHeader(http.StatusOK)
        return
    }
    if err != nil || commandeID <= 0 {
        http.Error(
            w,
            "ID de commande Stripe invalide",
            http.StatusBadRequest,
        )
        return
    }

    switch string(event.Type) {

    // Paiement réussi.
    case "checkout.session.completed",
        "checkout.session.async_payment_succeeded":

        // Un Checkout completed peut ne pas être encore payé
        // selon le moyen de paiement utilisé.
        if sessionStripe.PaymentStatus != "paid" {
            w.WriteHeader(http.StatusOK)
            return
        }

        referencePaiement := paymentIntentID(
            sessionStripe.PaymentIntent,
        )

        if referencePaiement == "" {
            http.Error(
                w,
                "PaymentIntent Stripe manquant",
                http.StatusBadRequest,
            )
            return
        }

        var commande Commande

        err = scannerCommande(
            s.db.QueryRow(
                `SELECT `+colonnesCommande+`
                 FROM commandes
                 WHERE id = $1`,
                commandeID,
            ),
            &commande,
        )

        if err != nil {
            http.Error(
                w,
                "commande introuvable",
                http.StatusBadRequest,
            )
            return
        }

        // Vérification du fournisseur.
        if commande.Fournisseur != "stripe" {
            http.Error(
                w,
                "commande non liée à Stripe",
                http.StatusBadRequest,
            )
            return
        }

        // Webhook reçu plusieurs fois : aucune double confirmation.
        if commande.Statut == "payee" {
            w.WriteHeader(http.StatusOK)
            return
        }

        if commande.Statut != "en_attente" {
            w.WriteHeader(http.StatusOK)
            return
        }

        // Vérification du montant.
        montantAttendu := int64(
            math.Round(commande.Montant * 100),
        )

        if sessionStripe.AmountTotal != montantAttendu {
            http.Error(
                w,
                "montant Stripe différent du montant de la commande",
                http.StatusBadRequest,
            )
            return
        }

        // Vérification de la devise.
        if strings.ToLower(sessionStripe.Currency) != "eur" {
            http.Error(
                w,
                "devise Stripe invalide",
                http.StatusBadRequest,
            )
            return
        }

        // Confirmation dans le système UpcycleConnect.
        // Cela déclenche les opérations associées à la commande.
        // La session payée (cs_…) doit être la dernière créée pour la commande ; le
        // PaymentIntent (pi_…) est gardé comme référence du paiement.
        _, err = s.confirmerCommande(
            commandeID,
            sessionStripe.ID,
            referencePaiement,
        )

        if err != nil {
            http.Error(
                w,
                fmt.Sprintf(
                    "confirmation de commande impossible : %v",
                    err,
                ),
                http.StatusInternalServerError,
            )
            return
        }

        w.WriteHeader(http.StatusOK)
        return

    // Session Stripe expirée.
    case "checkout.session.expired":

        // Une ancienne session (remplacée par « Payer » sur la page de paiement) expire sans
        // annuler la commande : seule l'expiration de la session en cours compte.
        if !s.estSessionEnCours(commandeID, sessionStripe.ID) {
            w.WriteHeader(http.StatusOK)
            return
        }
        err := s.annulerCommande(
            commandeID,
            "expiree",
        )

        if err != nil &&
            !errors.Is(err, errCommandeTerminee) &&
            !errors.Is(err, errCommandeIntrouvable) {

            http.Error(
                w,
                "expiration de commande impossible",
                http.StatusInternalServerError,
            )
            return
        }

        w.WriteHeader(http.StatusOK)
        return

    // Paiement asynchrone échoué.
    case "checkout.session.async_payment_failed":

        if !s.estSessionEnCours(commandeID, sessionStripe.ID) {
            w.WriteHeader(http.StatusOK)
            return
        }
        err := s.annulerCommande(
            commandeID,
            "annulee",
        )

        if err != nil &&
            !errors.Is(err, errCommandeTerminee) &&
            !errors.Is(err, errCommandeIntrouvable) {

            http.Error(
                w,
                "annulation de commande impossible",
                http.StatusInternalServerError,
            )
            return
        }

        w.WriteHeader(http.StatusOK)
        return

    default:
        // Les autres événements Stripe ne sont pas utilisés.
        w.WriteHeader(http.StatusOK)
        return
    }
}

// estSessionEnCours indique si sessionID est la session Stripe actuellement enregistrée pour
// la commande (commandes.reference_externe), c'est-à-dire la seule encore payable.
func (s *Serveur) estSessionEnCours(commandeID int, sessionID string) bool {
    var enCours sql.NullString
    if err := s.db.QueryRow("SELECT reference_externe FROM commandes WHERE id = $1", commandeID).Scan(&enCours); err != nil {
        return false
    }
    return enCours.Valid && enCours.String != "" && enCours.String == sessionID
}
