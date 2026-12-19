# Deploiement

Deux chemins, selon ce que vous voulez obtenir.

## DigitalOcean App Platform (rapide, interface web)

1. Tableau de bord DigitalOcean, onglet Apps, puis Create App.
2. Source: GitHub, autoriser DigitalOcean a lire le compte, choisir le depot
   `SFTR-E-learning/plateforme-enseignants`, branche `main`.
3. DigitalOcean detecte le `Dockerfile` a la racine: garder cette source.
4. HTTP Port: 8080. Instance: la plus petite suffit pour une demonstration.
5. Variables d'environnement, pour la demonstration:
   - `SIMULATE_PAYMENTS` = `true`
   - `SEED_DEMO` = `true`
   - `DATA_DIR` = `/app/data`
6. Create App, puis attendre la fin du build. L'adresse est en
   `https://<nom>.ondigitalocean.app`.

Le fichier `.do/app.yaml` reprend cette configuration: Apps, Create App,
onglet "Create from spec", coller son contenu.

Points a connaitre:

- Le disque d'un conteneur App Platform est ephemere. Sans volume attache, la
  base JSON et les televersements repartent de zero a chaque deploiement, ce
  qui suffit pour une demonstration avec `SEED_DEMO=true`, pas pour des clients
  reels. Pour conserver les donnees, attacher un volume sur `/app/data`.
- L'application ne demarre pas sans mode de paiement: soit `SIMULATE_PAYMENTS`
  vaut `true`, soit `CHARGILY_SECRET_KEY` est definie.
- Ne jamais laisser `SEED_DEMO=true` sur une instance ouverte a de vrais
  utilisateurs: les comptes de demonstration ont des mots de passe publics.

## Droplet (complet, donnees conservees)

Sur un droplet Ubuntu avec Docker:

```
docker build -t plateforme-enseignants .
docker run -d --name plateforme -p 80:8080 \
  -v plateforme-data:/data \
  -e SIMULATE_PAYMENTS=true -e SEED_DEMO=true \
  plateforme-enseignants
```

`/data` est le seul etat a conserver: base JSON, televersements, secret JWT.
Pour la production, retirer `SIMULATE_PAYMENTS` et `SEED_DEMO` et definir
`CHARGILY_SECRET_KEY`, `CHARGILY_BASE_URL` et `PUBLIC_URL`.

Placer ensuite un proxy TLS devant le conteneur, ou ouvrir le port 443 avec un
certificat, pour que les mots de passe et les paiements circulent chiffres.
