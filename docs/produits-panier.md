# Produits et panier

## Utilisation avec Docker Desktop

Depuis la racine du dépôt, avec Docker Desktop démarré :

```powershell
docker compose --profile app up -d --build --wait
Invoke-RestMethod http://localhost:8080/health
```

Le profil `app` lance PostgreSQL, Mailpit et l’API. Les identifiants de développement
sont configurables dans `.env`, à partir de `.env.example`. `HTTP_PORT` et
`POSTGRES_PORT` définissent les ports hôte, par défaut 8080 et 5432.

Les catégories Informatique et Livres sont ajoutées automatiquement à la
création de la base.

### Base existante

Si la base a été créée avant la migration 006, lancer cette commande une fois.
Elle conserve les produits, les comptes et les catégories existantes.

```powershell
docker compose exec -T db sh -c 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -f /docker-entrypoint-initdb.d/006_seed_categories.sql'
```

### Comptes et interfaces

Créez un client depuis l'accueil de `go run ./cmd/client` ou via
`POST /api/auth/register`, puis confirmez son compte avec
le code reçu dans [Mailpit](http://127.0.0.1:8025). Les requêtes sont détaillées
dans le [guide de connexion](../README.md#authentification-et-utilisateurs).
Pour créer le premier administrateur, utilisez la commande suivante puis
saisissez son adresse et son mot de passe.

```powershell
docker compose run --rm init-admin
```

Ouvrir deux terminaux à la racine du dépôt pour les interfaces :

```powershell
go run ./cmd/admin
```

```powershell
go run ./cmd/client
```

Les identifiants sont saisis à la connexion. `API_URL` permet de changer
l’adresse de l’API (défaut : `http://localhost:8080`). `API_TOKEN` permet
de réutiliser un jeton existant à la place du formulaire de connexion.

1. Dans l’administration, appuyer sur `n` pour créer un clavier : catégorie
   Informatique, prix HT `5000`, TVA `2000`, stock `10`. Il coûte **60 € TTC**.
2. Créer un livre dans la catégorie Livres : prix HT `1000`, TVA `550`,
   stock `5`. Il coûte **10,55 € TTC**.
3. Dans le client, rechercher le clavier avec `/`, ouvrir sa fiche avec
   Entrée et appuyer sur `a` pour ajouter deux unités : **120 € TTC**.
4. Ajouter une autre unité du même produit : une seule ligne subsiste,
   en quantité trois, pour **180 € TTC**. `m` remplace la quantité et `d`
   retire la ligne sélectionnée.
5. Demander une quantité supérieure au stock : l’opération est refusée et
   le panier reste inchangé. Quitter et reconnecter le client pour vérifier
   sa persistance, puis utiliser un autre compte pour vérifier leur séparation.

Les flèches changent la sélection, Entrée ouvre la fiche, Échap revient au
catalogue, `b` ouvre le panier, `r` actualise et `q` quitte. Les identifiants
`PDT-…` sont visibles dans les fiches. Pour supprimer un filtre, ouvrir `/`,
laisser tous les champs vides et valider : `c` conserve la recherche courante.
Les formulaires demandent des centimes et des points de base, pas des euros
ni des pourcentages décimaux.

La recherche propose les catégories par leur nom, avec une option « Toutes
les catégories ». Le panier affiche son code `BSK-…`. Le changement de compte
révoque la session précédente et efface les données affichées avant la connexion.

L’application admin permet aussi d’ouvrir la gestion des commandes avec `o`.
Dans le panier client, `p` ouvre le paiement simulé avec la session courante ;
`o` ouvre le menu des commandes. L’option « Retour au catalogue » revient aux
produits sans déconnexion. Voir [Commandes et paiement](commandes.md).

```powershell
docker compose --profile app down
```

Cette commande conserve `postgres_data`. Les migrations sont exécutées
uniquement à l’initialisation d’une base neuve.

## Utilisation avec le serveur de développement

Avec la version de Go indiquée dans `go.mod`, démarrez la base et Mailpit
avant de lancer le serveur.

```powershell
docker compose up -d --wait db mailpit
go run ./cmd/server
```

Ne pas lancer ce serveur sur le même port que le serveur conteneurisé.
Le processus Go lit `POSTGRES_HOST`, `POSTGRES_PORT`, `POSTGRES_DB`,
`POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_SSLMODE` et `HTTP_ADDR`.
Il ne charge pas `.env` lui-même ; exporter les valeurs personnalisées dans
le terminal. Les valeurs par défaut correspondent à la base locale Compose.

## Accès client par SSH

Créer une clé d’hôte de développement une fois et vérifier son empreinte :

```powershell
New-Item -ItemType Directory -Force .ssh
if (-not (Test-Path .ssh/host_ed25519)) {
    ssh-keygen -t ed25519 -f .ssh/host_ed25519
}
ssh-keygen -lf .ssh/host_ed25519.pub
go run ./cmd/ssh-client
```

Le serveur lit une clé sans phrase de passe. `.ssh/` est exclu de Git et du
contexte Docker. `SSH_HOST_KEY` permet de choisir une autre clé et `SSH_ADDR`
une autre adresse d’écoute (défaut : `127.0.0.1:2222`).

Dans un autre terminal, comparer l’empreinte à la première connexion et
utiliser le mot de passe du compte API :

```powershell
ssh -t -p 2222 -l 'adresse-choisie@example.com' localhost
```

La session affiche la même interface client et suit les redimensionnements
du terminal. Les connexions ont des jetons séparés, révoqués à la fermeture.
Pour changer de compte, fermer la connexion et en ouvrir une nouvelle.
Le serveur expose uniquement l’interface client, sans shell système.
Pour s'inscrire ou récupérer un compte avant connexion, utiliser
`ssh -t -p 2222 boutique@localhost`. Voir [Comptes et utilisateurs](comptes-utilisateurs.md).

## Intégration avec les autres modules

Les routes privées réutilisent le jeton Bearer délivré par l’authentification.
Le rôle `admin` est requis pour créer un produit ; le propriétaire du panier
est déterminé par le compte authentifié.

| Méthode | Route | Opération |
| --- | --- | --- |
| GET | `/api/categories` | Catégories disponibles, accès public |
| GET | `/api/products` | Catalogue actif et recherche, accès public |
| GET | `/api/products/{id}` | Fiche produit, accès public |
| POST | `/api/admin/products` | Création réservée à l’administrateur |
| GET | `/api/cart` | Panier du compte connecté |
| POST | `/api/cart/items` | Ajout de `product_id` et `quantity` ; cumul si déjà présent |
| PATCH | `/api/cart/items/{id}` | Remplacement de `quantity` |
| DELETE | `/api/cart/items/{id}` | Suppression d’une ligne du panier connecté |

Les chemins et références JSON utilisent les UUID techniques. Les identifiants
métier des nouveaux produits et paniers suivent les formats `PDT-XXXXXX` et
`BSK-XXXXXX`, avec six caractères alphanumériques. Les codes existants sont
conservés. Les lignes de panier portent le préfixe `ITM`. Le JSON de succès
est un objet direct ; les listes utilisent `{"items":[]}` et les erreurs
`{"error":"message"}`. La création retourne 201, les lectures et mutations
de quantité 200, la suppression 204.

Création d’un produit :

```json
{
  "category_id": "550e8400-e29b-41d4-a716-446655440000",
  "name": "Clavier",
  "description": "Clavier mécanique",
  "price_ht_cents": 5000,
  "vat_rate_basis_points": 2000,
  "stock": 10
}
```

La description est optionnelle. Les autres champs sont requis ; le serveur
génère les identifiants et crée le produit actif. Le nom contient de 1 à
200 caractères, la catégorie doit exister, prix/TVA/stock sont positifs ou
nuls et les quantités de panier strictement positives. Les dépassements
de capacité sont refusés.

La recherche combine `name`, `description`, `category_id`, `min_price_ht_cents`,
`max_price_ht_cents`, `min_price_ttc_cents` et `max_price_ttc_cents` avec un ET.
Les textes sont recherchés par sous-chaîne sans distinction de casse ; les
bornes de prix sont inclusives. Un produit inactif est absent du catalogue.

Les montants sont en centimes et la TVA en points de base (`2000` = 20 %).
Le TTC est arrondi par unité au centime le plus proche, demi-centime vers le
haut, puis multiplié par la quantité. Le total est la somme des lignes.

Le panier utilise les prix actuels et ne réserve pas de stock. Une modification
refuse un produit inactif ou une quantité supérieure au stock. Le paiement
doit refaire ces contrôles. `CartRepository.LockForCheckout(ctx, tx, userID)`
verrouille le panier puis ses produits dans l’ordre des UUID et retourne
les lignes et montants vérifiés. `ClearInTransaction(ctx, tx, userID)` vide
le panier dans cette même transaction, après les écritures de commande,
paiement et stock. Tous les écrivains doivent respecter cet ordre de verrous.

Les erreurs retournent 400 pour une entrée invalide, 401 pour un jeton absent
ou invalide, 403 pour un rôle insuffisant, 404 pour une ressource absente et
409 pour un stock insuffisant ou un produit indisponible. Une ligne appartenant
à un autre compte est traitée comme introuvable.

## Tests

```powershell
go test ./...
go vet ./...
go build ./...
```

Les tests PostgreSQL utilisent `TEST_DATABASE_URL` et créent un schéma
temporaire par test, supprimé ensuite. Sans cette variable, ils sont ignorés.
Les tests couvrent les prix, filtres, droits, quantités, ajouts concurrents,
rollback de checkout, formulaires et sessions SSH.

Pour tester avec une base neuve sans toucher au volume de travail :

```powershell
docker compose -p p2-check -f compose.test.yml up -d --build --wait
$dbEndpoint = docker compose -p p2-check -f compose.test.yml port db 5432
$dbPort = ($dbEndpoint.Trim() -split ':')[-1]
$env:TEST_DATABASE_URL = "postgres://ecommerce:local_test_only@127.0.0.1:$dbPort/ecommerce?sslmode=disable"
go test -count=1 -v ./tests/integration
Remove-Item Env:TEST_DATABASE_URL
docker compose -p p2-check -f compose.test.yml down
```

Le test `TestCatalogueCartCheckout` couvre le parcours produits → panier →
paiement → commande, le stock et les droits. Les tests de navigation couvrent
le passage au paiement et le retour au catalogue avec la même session.
