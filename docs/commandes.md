# Commandes et paiement

## Démonstration avec Docker Desktop

Depuis la racine du dépôt, lancez la base PostgreSQL temporaire et le serveur HTTP. La première compilation peut prendre quelques minutes.

```powershell
docker compose -f tests/demo/compose.yaml up -d --wait
docker compose -f tests/demo/compose.yaml exec api /tmp/client
```

Ouvrez un autre terminal pour l'administration.

```powershell
docker compose -f tests/demo/compose.yaml exec api /tmp/admin
```

Les trois comptes de démonstration sont déjà confirmés et utilisent le mot de
passe fictif `demo-commandes`. Pour un nouveau compte, l'API de démonstration
écoute sur le port 18080. Consultez son code dans [Mailpit](http://127.0.0.1:18025)
puis validez-le via `POST /api/auth/confirm`.

| Compte | Usage |
|---|---|
| `client@demo.test` | Panier préparé avec deux carnets et un livre |
| `lea@demo.test` | Deuxième cliente pour vérifier la confidentialité des commandes |
| `admin@demo.test` | Création de commandes et gestion des statuts |

1. Connectez-vous avec `client@demo.test`, ouvrez le panier avec `b` puis le paiement avec `p`. Le panier affiche deux carnets à 6 € et un livre à 10,55 €, soit **22,55 € TTC** avec livraison offerte.
2. Saisissez exclusivement les données fictives `4242424242424242`, `12/39` et `123`. Sélectionnez **Payer** et ouvrez le détail de la commande. Le serveur vide le panier après validation.
3. Depuis l'administration, ouvrez les commandes avec `o`, sélectionnez cette commande et passez-la en livraison. Ouvrez **Mes commandes** côté client avec `o` pour voir le nouveau statut.
4. Créez une commande pour `lea@demo.test`. Sélectionnez les articles avec Espace, validez avec Entrée puis renseignez les quantités. Annulez cette commande et saisissez un motif. Vérifiez le résultat avec le compte de Léa.

Les flèches permettent de naviguer et de faire défiler un récapitulatif. Échap revient au menu et Ctrl+C ferme la session. Une fenêtre de 80 colonnes et 24 lignes facilite la lecture.

La démo expose l'API sur `http://127.0.0.1:18080`. Les données de démonstration sont en mémoire et disparaissent à l'arrêt du conteneur PostgreSQL. Pour remettre le panier initial, arrêtez la démo puis relancez-la.

```powershell
docker compose -f tests/demo/compose.yaml down
```

## Accès SSH client et administrateur

Dans la démo démarrée, créez une clé utilisateur de test dans un dossier temporaire et une clé d'hôte propre au conteneur. Ces commandes sont prévues pour PowerShell. Seule la clé publique utilisateur est copiée vers le serveur.

```powershell
$demo = Join-Path $env:TEMP ([guid]::NewGuid().ToString())
New-Item -ItemType Directory -Path $demo
ssh-keygen -t ed25519 -f "$demo/admin"
docker compose -f tests/demo/compose.yaml cp "$demo/admin.pub" api:/tmp/admin.pub
docker compose -f tests/demo/compose.yaml exec api ssh-keygen -t ed25519 -f /tmp/host_key
docker compose -f tests/demo/compose.yaml exec -d api /tmp/ssh-client
docker compose -f tests/demo/compose.yaml exec -d api /tmp/ssh-admin
```

Laissez la phrase secrète de la **clé d'hôte temporaire** vide. Comparez son empreinte avec celle affichée à chaque première connexion.

Sur le port 2222, le client utilise le mot de passe de son compte. Les touches `b`, `p` et `o` permettent de consulter le panier, de payer puis de retrouver la commande.

```powershell
ssh -t -o "UserKnownHostsFile=$demo/known_hosts" -p 2222 -l client@demo.test 127.0.0.1
```

Sur le port 2223, la clé SSH autorise l'ouverture du terminal administrateur. Connectez-vous à l'application avec `admin@demo.test`. Utilisez `n` pour créer un produit et `o` pour gérer les commandes. **Retour au catalogue** conserve la connexion. L'API vérifie le rôle administrateur sur chaque opération.

```powershell
ssh -t -o "UserKnownHostsFile=$demo/known_hosts" -i "$demo/admin" -p 2223 admin@127.0.0.1
```

## Utilisation avec le serveur de développement

Pour créer le premier compte administrateur, utilisez `docker compose run --rm init-admin`
depuis la racine du projet. Les identifiants restent à votre choix et sont distincts des comptes de démonstration.

Avec Go 1.27 et la base habituelle du projet, démarrez `go run ./cmd/server` puis lancez `go run ./cmd/client` ou `go run ./cmd/admin`. Les interfaces utilisent `API_URL`, par défaut `http://localhost:8080`. Les données de la démo restent séparées.

Pour `go run ./cmd/ssh-admin`, renseignez `SSH_HOST_KEY` avec le chemin de la clé privée du serveur et `SSH_ADMIN_PUBLIC_KEY` avec le chemin du fichier contenant une clé publique autorisée. Le serveur écoute par défaut sur `127.0.0.1:2223`. La variable `SSH_ADMIN_ADDR` permet de changer cette adresse. Le [serveur SSH client](produits-panier.md#accès-client-par-ssh) utilise le port 2222.

## Intégration avec les autres modules

L'API utilise le jeton Bearer délivré par `POST /api/auth/login`. Le rôle client est `customer` et le rôle administrateur est `admin`. Le compte authentifié détermine le panier et les commandes consultables.

| Méthode | Route | Opération |
|---|---|---|
| GET | `/api/payments/preview` | Articles du panier, TTC et version à confirmer |
| POST | `/api/payments` | Paiement fictif avec `version`, `card_number`, `expiry` au format MM/AA et `cvc` |
| GET | `/api/orders` | Commandes du client |
| GET | `/api/orders/{code}` | Articles, prix lors de l'achat et changements de statut |
| GET | `/api/admin/orders` | Toutes les commandes |
| GET | `/api/admin/orders/{code}` | Détail pour l'administration |
| GET | `/api/admin/users` | Comptes sans mot de passe, filtrables par `?role=customer` ou `?role=admin` |
| GET | `/api/admin/orders/options` | Clients et produits disponibles. Le formulaire utilise `?products_only=true` après la sélection du client. |
| POST | `/api/admin/orders` | `customer_email` et liste `items` de couples `product_code` et `quantity` |
| PATCH | `/api/admin/orders/{code}/status` | `status` et `reason` obligatoire pour annuler |

Le code de commande suit le format `CMD-XXXXXX`. Le panier sauvegardé provient de `carts` et `cart_items`. Les produits doivent être actifs et disposer d'un stock suffisant. Les montants sont en centimes et le taux de TVA en points de base, par exemple `2000` pour 20 %. La fonction `order.PriceTTC` arrondit le prix unitaire au centime avant multiplication par la quantité.

Le serveur relit le panier dans une transaction. Il compare sa version à celle présentée au client, réserve les stocks et enregistre la commande, ses lignes, le paiement et le statut initial. Une erreur annule toutes ces opérations. Le numéro de carte et le CVC restent hors de la base.

Un achat simulé démarre à `paid`. Une commande créée par l'administration démarre à `pending` et réserve les articles sans toucher au panier du client. Elle peut avancer vers `paid`, `shipping` puis `delivered`. L'annulation avant livraison restitue le stock une seule fois. La simulation ne gère aucun débit ni remboursement réel.

## Tests

```powershell
go test ./...
go vet ./...
go build ./...
```

Le test d'intégration PostgreSQL utilise une base de test dédiée indiquée dans `TEST_DATABASE_URL`. Il crée un schéma temporaire et le supprime à la fin. Sans cette variable, le test PostgreSQL est ignoré. Pour l'exécuter dans la démo, utilisez la commande suivante.

```powershell
docker compose -f tests/demo/compose.yaml exec -e TEST_DATABASE_URL=postgres://ecommerce:local_demo@db:5432/ecommerce?sslmode=disable api go test -count=1 -v ./tests/integration
```
