# Pack d'icônes Nozcast (variante B : croissant + forme d'onde)

Couleurs : fond #12100D, terracotta #E58B64, sauge #A9BC8E.

## android/res  -> à fusionner dans app/src/main/res du projet Android
- drawable/ic_launcher_foreground.xml : premier plan de l'icône adaptative (dessin dans la zone sûre de 66 dp)
- drawable/ic_launcher_monochrome.xml : version monochrome (icône thématique d'Android 13+)
- values/ic_launcher_background.xml   : couleur de fond
- mipmap-anydpi-v26/ic_launcher.xml et ic_launcher_round.xml : icône adaptative (fond + premier plan + monochrome)
Il faut supprimer les anciennes icônes du modèle (ic_launcher*.webp, ic_launcher_foreground.xml / background du modèle) pour éviter les doublons.

## app/
- nozcast-logo.svg (fond transparent) et nozcast-logo-512.png : logo à afficher dans l'appli (écran de connexion, à propos)

## web/  -> pour l'interface d'administration du serveur
- favicon.svg, favicon.ico (16/32/48), favicon-32.png, icon-192.png, icon-512.png, apple-touch-icon.png (180)
Les petites tailles (16 px) montrent surtout le croissant : c'est normal.
