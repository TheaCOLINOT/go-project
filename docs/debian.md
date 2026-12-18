# Héberger la boutique sur Debian depuis un bastion

Dans votre navigateur, ouvrez le bastion, choisissez la machine Debian et
ouvrez son terminal. C'est dans ce terminal que s'affiche la boutique.
L'adresse du bastion reste celle du portail d'accès.

Ce guide crée une instance privée pour le projet de cours. Par défaut, le
fichier `compose.debian.yaml` démarre PostgreSQL, l'API et Mailpit sans
publier de ports. Le volume `boutique-go_postgres_data` conserve vos
données. La base neuve contient deux catégories et aucun compte de démo.

## 1. Vérifier la machine

```sh
cat /etc/os-release
docker version
docker compose version
command -v unzip openssl python3
```

Utilisez un compte autorisé à gérer Docker. Si nécessaire, suivez le
[guide d'installation de Docker et du plugin Compose sur Debian](https://docs.docker.com/engine/install/debian/)
ou demandez l'installation à l'administrateur. Si votre accès passe par sudo,
préfixez les commandes Docker avec `sudo`. Réservez cet accès à l'équipe
d'administration. Le [groupe Docker](https://docs.docker.com/engine/install/linux-postinstall/)
donne des privilèges équivalents à ceux de root.

La première compilation télécharge des images Docker et des modules Go.
Go est fourni par l'image de compilation. Les outils Debian utiles ici sont
`unzip`, `openssl`, `python3` et, pour l'étape facultative, `openssh-client`.

## 2. Transférer et démarrer le projet

Transférez `go-project.zip` dans le dossier personnel de votre compte Debian
avec la fonction de transfert du bastion si elle existe, ou avec le moyen
autorisé sur ce serveur. Pour une première installation, vérifiez que le
dossier `$HOME/go-project` est libre.

```sh
cd "$HOME"
unzip -n go-project.zip
cd go-project
ls compose.debian.yaml
```

Depuis la racine du projet, créez le fichier de configuration avec un
mot de passe aléatoire. Gardez ce fichier privé lors des mises à jour.

```sh
umask 077
if [ ! -e .env ]; then
  secret=$(openssl rand -hex 32) && printf 'POSTGRES_PASSWORD=%s\nBOUTIQUE_UID=%s\nBOUTIQUE_GID=%s\n' "$secret" "$(id -u)" "$(id -g)" > .env
  unset secret
fi
docker compose -f compose.debian.yaml config --quiet
docker compose -f compose.debian.yaml up -d --build --wait
docker compose -f compose.debian.yaml ps
docker compose -f compose.debian.yaml exec -T server /healthcheck && echo "API disponible"
```

Attendez le message **API disponible**. Avec le [démarrage en arrière-plan](https://docs.docker.com/reference/cli/docker/compose/up/),
vous pouvez fermer le bastion et revenir plus tard. Les services redémarrent
avec Docker sauf s'ils ont été arrêtés volontairement.

## 3. Ouvrir les interfaces

Créez le premier administrateur une seule fois. Saisissez une adresse de
test et un mot de passe réservé au projet, puis ouvrez l'administration.

```sh
docker compose -f compose.debian.yaml exec server /init-admin
docker compose -f compose.debian.yaml exec server /admin
```

Après connexion, `n` crée un produit, `u` gère les utilisateurs et `o` ouvre
les commandes. Créez par exemple un carnet à 500 centimes HT avec une TVA
de 2000 points de base et un stock de 10. Son prix TTC sera de 6 €.

Ouvrez un deuxième terminal sur la même machine pour le client.

```sh
cd "$HOME/go-project"
docker compose -f compose.debian.yaml exec server /client
```

Choisissez **Créer un compte**. Mailpit conserve les courriels de test dans
le réseau privé Docker. Dans un autre terminal d'administration, lisez le
dernier message et vérifiez le destinataire avant de saisir le code.

```sh
cd "$HOME/go-project"
docker compose -f compose.debian.yaml exec -T db wget -qO- http://mailpit:8025/api/v1/message/latest | python3 -c 'import json,sys; m=json.load(sys.stdin); print(m["To"][0]["Address"], m["Text"])'
```

Cette commande est réservée à l'administrateur de l'instance de test.
En cas de demandes simultanées, le dernier message peut concerner un autre
compte. Les codes restent dans Mailpit. Utilisez des comptes fictifs.
Pour une commande, sélectionnez un produit, appuyez sur `a`, ouvrez le
panier avec `b` et payez avec `p`. Voir le [paiement simulé](commandes.md).

## 4. Activer les deux serveurs SSH de la boutique si besoin

Les ports 2222 et 2223 doivent être libres sur Debian. Les connexions se
font depuis le terminal du bastion, sur la boucle locale de la machine.
Utilisez Docker Engine 28 ou ultérieur pour ces [ports locaux](https://docs.docker.com/engine/network/port-publishing/).
Le service SSH système de Debian conserve sa configuration.

Depuis le même compte Debian qu'à l'installation, générez la clé d'hôte et
la clé personnelle d'administration. Choisissez une phrase secrète pour la
clé personnelle. Seule sa partie publique est montée dans le conteneur.

```sh
cd "$HOME/go-project"
umask 077
mkdir -p .ssh "$HOME/.ssh"
test -f .ssh/host_ed25519 || ssh-keygen -t ed25519 -N '' -f .ssh/host_ed25519
test -f "$HOME/.ssh/boutique_admin" || ssh-keygen -t ed25519 -f "$HOME/.ssh/boutique_admin"
cp "$HOME/.ssh/boutique_admin.pub" .ssh/admin.pub
ssh-keygen -lf .ssh/host_ed25519.pub
docker compose -f compose.debian.yaml --profile ssh up -d --no-build --wait
```

Vérifiez que l'empreinte affichée à la première connexion correspond à celle
de la clé d'hôte. Dans deux terminaux distincts, lancez le client puis l'admin.

```sh
ssh -t -p 2222 boutique@127.0.0.1
ssh -t -o IdentitiesOnly=yes -i "$HOME/.ssh/boutique_admin" -p 2223 admin@127.0.0.1
```

L'option [`-t` de SSH](https://manpages.debian.org/trixie/openssh-client/ssh.1.en.html)
ouvre un terminal interactif. La clé autorise l'accès à l'écran de connexion
administrateur. L'application vérifie ensuite le compte et son rôle.
Chaque membre du groupe doit avoir son propre accès autorisé à Debian.
Ne partagez pas votre clé ni votre compte de bastion.

## 5. Sauvegarder et redémarrer

Sauvegardez la base avant toute mise à jour et gardez une copie protégée
hors du serveur. La deuxième commande affiche les journaux de diagnostic.

```sh
cd "$HOME/go-project"
umask 077
docker compose -f compose.debian.yaml exec -T db pg_dump -U ecommerce -d ecommerce -Fc > "$HOME/boutique-$(date +%Y%m%d-%H%M%S).dump"
docker compose -f compose.debian.yaml --profile ssh logs --tail 50
```

Pour arrêter les services en conservant les comptes et les commandes,
utilisez `docker compose -f compose.debian.yaml --profile ssh down`. Évitez
`--volumes` qui supprimerait la base. Pour relancer, reprenez la commande
`up` de l'étape 2 puis celle de l'étape 4 si vous utilisez SSH.

Les migrations SQL s'appliquent automatiquement sur un volume vide.
Pour une ancienne installation, vérifiez les migrations déjà appliquées.
Les procédures [006](produits-panier.md#base-existante) et
[007](comptes-utilisateurs.md#base-existante) utilisent le fichier Compose
de développement. Sur cette instance, remplacez `docker compose exec` par
`docker compose -f compose.debian.yaml exec`.
