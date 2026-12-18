# go-project

Application e-commerce en Go organisée en couches domain, application,
infrastructure et delivery : authentification, catalogue, recherche, panier,
paiement simulé et gestion des commandes, avec interfaces terminal et SSH.

Le lancement, les interfaces, les routes et les tests sont décrits dans
[Produits et panier](docs/produits-panier.md) et
[Commandes et paiement](docs/commandes.md), ainsi que dans
[Comptes et utilisateurs](docs/comptes-utilisateurs.md).

Pour ouvrir la boutique depuis le terminal d'un serveur Debian, suivez
le [guide d'hébergement privé avec Docker Compose](docs/debian.md).

Les conventions de code et d'architecture sont décrites dans
[CONVENTIONS.md](CONVENTIONS.md).

## Base de données

Copiez `.env.example` vers `.env` puis démarrez PostgreSQL et la boîte locale
Mailpit avec Docker Compose.

```sh
docker compose up -d --wait db mailpit
```

Les migrations 001 à 007 sont exécutées dans l'ordre lors de la création du
volume `postgres_data`. La migration 006 ajoute les catégories Informatique et Livres.
Sur un volume existant, [appliquez la migration 006](docs/produits-panier.md#base-existante)
une seule fois pour ajouter les catégories manquantes en conservant vos données.
Les identifiants de développement sont configurables dans `.env`.
La migration 007 permet de supprimer un compte en conservant ses commandes.
Sur une base existante, [appliquez-la avant de lancer cette version](docs/comptes-utilisateurs.md#base-existante).

La commande suivante crée le premier compte administrateur, déjà confirmé.

```sh
docker compose run --rm init-admin
```

En développement, [Mailpit](http://127.0.0.1:8025) reçoit les codes de
confirmation et de réinitialisation localement. L'API lancée par Docker joint
`mailpit:1025`. Avec `go run ./cmd/server`, la valeur par défaut est
`localhost:1025`. Les variables `SMTP_HOST`, `SMTP_PORT`, `SMTP_FROM`,
`SMTP_USERNAME` et `SMTP_PASSWORD` permettent de changer de serveur SMTP.

Le serveur lit également les variables `POSTGRES_HOST`, `POSTGRES_PORT`,
`POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD` et `POSTGRES_SSLMODE`.
Il démarre le serveur HTTP sur `HTTP_ADDR` (par défaut `:8080`) et expose
`GET /health` ainsi que les routes d'authentification ci-dessous. Après avoir
démarré la base, lancez `go run ./cmd/server` puis ouvrez
`http://localhost:8080/health`. Les valeurs par défaut de PostgreSQL
correspondent à la configuration locale Docker Compose ; remplacez le mot de
passe de développement hors environnement local.

### Authentification et utilisateurs

- `POST /api/auth/register` — crée un compte client (`email`, `password`).
- `POST /api/auth/login` — vérifie les identifiants et la confirmation du
  compte, puis renvoie un jeton Bearer valable 24 heures. Un compte non
  confirmé reçoit une réponse `403` (`account is not confirmed`) et aucun
  jeton ; confirmez-le avec `/api/auth/confirm` avant de vous connecter.
- `POST /api/auth/confirm` — confirme un compte avec son adresse e-mail et le
  code à 6 chiffres envoyé lors de l'inscription.
- Les codes de confirmation et de réinitialisation expirent au bout de
  15 minutes. Un code utilisé ou expiré ne peut plus être accepté.
- `POST /api/auth/resend-confirmation` — génère un nouveau code de confirmation
  pour un compte non confirmé.
- `POST /api/auth/forgot-password` — demande un code à 6 chiffres valable
  15 minutes pour réinitialiser le mot de passe. Renvoie toujours `204 No
  Content` pour une adresse valide, qu'un compte existe ou non.
- `POST /api/auth/reset-password` — remplace le mot de passe avec l'e-mail, le
  code de réinitialisation et le nouveau mot de passe.
- `GET /api/users/me` — renvoie le profil authentifié.
- `POST /api/auth/logout` — révoque le jeton Bearer utilisé.

Commencez par inscrire un client.

```sh
curl -X POST http://localhost:8080/api/auth/register \
  -H "Content-Type: application/json" \
  -d '{"email":"ada@example.com","password":"correct-horse-battery"}'
```

Ouvrez Mailpit, puis remplacez `123456` par le code reçu pour ce compte.

```sh
curl -X POST http://localhost:8080/api/auth/confirm \
  -H "Content-Type: application/json" \
  -d '{"email":"ada@example.com","code":"123456"}'
```

Le compte confirmé peut se connecter depuis le terminal client ou via l'API.

```sh
curl -X POST http://localhost:8080/api/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"ada@example.com","password":"correct-horse-battery"}'
```

Le jeton `access_token` renvoyé par la connexion s'envoie dans l'en-tête
`Authorization: Bearer <jeton>` pour consulter le profil ou se déconnecter.
Une adresse e-mail valide et un mot de passe de 8 à 256 octets sont requis.
Les mots de passe sont stockés sous forme de hachages PBKDF2-SHA256 salés et
les jetons ne sont stockés qu'avec leur empreinte. Les réponses utilisateur
n'exposent jamais le hachage du mot de passe.

Arrêter le service sans supprimer les données :

```sh
docker compose down
```

## Prérequis

- Go 1.27 ou supérieur
- Docker Compose

## Lancer le point d'entrée historique

```sh
go run .
```

## Vérifier et compiler le projet

```sh
go test ./...
go build ./...
```

Le serveur s'exécute depuis `cmd/server` :

```sh
go run ./cmd/server
```

Les autres exécutables sont disponibles dans `cmd/client`, `cmd/admin`,
`cmd/ssh-client` et `cmd/ssh-admin`. Dans le catalogue, `o` ouvre les commandes ;
dans le panier, `p` ouvre le paiement simulé, avec la même session.

Le [guide de démonstration SSH](docs/commandes.md#accès-ssh-client-et-administrateur)
décrit le lancement simultané du client sur le port 2222 et de l'administration
sur le port 2223. Le terminal administrateur propose la création de produits
avec `n`, la gestion des commandes avec `o` et celle des utilisateurs avec `u`.
Le client propose l'inscription et la récupération du compte depuis l'accueil,
également accessible avec `ssh -t -p 2222 boutique@localhost`.
