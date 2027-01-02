# Installer Nozcast sur le téléphone

Commandes à lancer dans PowerShell, depuis le dossier `android` du dépôt.

## Une seule fois : la clé de signature

Android n'accepte une mise à jour que si elle est signée avec la même clé. **Gardez une copie du
fichier de clé et de son mot de passe** : sans eux, il faudra désinstaller l'appli (donc perdre ses
réglages et les épisodes du téléphone) pour en installer une nouvelle version. Ne les mettez jamais dans
Git.

1. Créer la clé avec `keytool`, livré avec le JDK d'Android Studio (dossier `jbr\bin`). La commande
   demande un mot de passe : lettres et chiffres seulement. Rangez le fichier hors du dépôt.

   ```powershell
   keytool -genkeypair -keystore "$HOME\nozcast.jks" -alias nozcast -keyalg RSA -keysize 4096 -validity 10000 -dname "CN=Nozcast"
   ```

2. Copier le modèle, puis le remplir. `keystore.properties` est ignoré par Git ; seul le modèle
   `keystore.properties.example` est versionné.

   ```powershell
   Copy-Item keystore.properties.example keystore.properties
   notepad keystore.properties
   ```

   `storeFile` est le chemin du fichier de clé (avec des `/`), `password` son mot de passe et `alias`
   le nom donné à `-alias`.

## Une seule fois : le téléphone

Réglages > À propos du téléphone > toucher 7 fois « Numéro de build ». Puis Système > Options pour
les développeurs > activer « Débogage USB ». Brancher le câble et accepter la demande à l'écran.

## À chaque version

```powershell
.\gradlew.bat assembleRelease
```

```powershell
adb -d install -r app\build\outputs\apk\release\app-release.apk
```

`adb` est dans le dossier `platform-tools` du SDK Android. `-d` vise le téléphone branché, même si
l'émulateur tourne. `-r` met à jour en gardant les données.

## Premier lancement : saisir son serveur

L'appli ne connaît aucun serveur d'avance. Dans l'onglet Réglages, touchez « Modifier » puis saisissez :

- **Adresse** : celle de votre serveur Nozcast, par exemple `https://nozcast.example.com`. Vous pouvez la
  coller depuis le navigateur : le chemin est ignoré. Sans protocole, `https://` est ajouté.
- **Jeton d'API** : à créer dans l'interface web du serveur, puis à coller ici. Il reste sur le
  téléphone et n'est jamais écrit dans le projet.

Touchez « Tester et enregistrer » : l'appli contacte le serveur et affiche « Connecté ».

Android bloque le HTTP en clair : utilisez une adresse en `https://`. Seule exception, pour le
développement, le build debug autorise `http://` vers `10.0.2.2` (le PC qui héberge l'émulateur,
par exemple `10.0.2.2:8080`) et `localhost`. Pour un autre serveur en HTTP sur votre réseau local,
ajoutez son adresse dans `app/src/debug/res/xml/network_security_config.xml`.

## Pour développer : serveur de debug pré-rempli (facultatif)

Dans `local.properties` (ignoré par Git), ajoutez `nozcast.debug.url=` et `nozcast.debug.token=`
pour que le build debug se connecte sans saisie. Ces valeurs n'entrent jamais dans la version release.
