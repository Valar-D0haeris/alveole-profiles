# Alvéole

Un Claude Desktop séparé par compte, côte à côte sur le même ordinateur. [English](README.md)

> Projet non officiel, sans lien avec Anthropic ni approbation de sa part. « Claude » est une marque d'Anthropic. Chaque compte reste soumis à ses propres conditions ; Alvéole ne partage pas les comptes et ne change pas leurs limites.

- **Séparé** : chaque profil a sa connexion, ses réglages, son icône et son raccourci.
- **Les mêmes projets, si vous voulez** : choisissez les projets Claude Code à retrouver dans un profil. Les conversations ne sont pas dupliquées.
- **Partout** : application, claude.ai dans un navigateur réservé, Claude Code dans un terminal.
- **Léger** : un seul programme d'environ 9 Mo. Aucun service, aucune télémétrie, rien n'est envoyé sur le réseau.

| Système | État |
|---|---|
| Windows 10, 11 | en développement, utilisable |
| Ubuntu 22.04+, Debian 12+ | bêta : testé sans compte connecté, [testeurs bienvenus](docs/adr/0004-linux.md) |
| macOS | prévu ; seul le moteur commun compile pour l'instant |

## Installer (Windows)

Avec [Go](https://go.dev/dl/) et [Claude Desktop](https://claude.ai/download) installés :

```powershell
go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/alveole.exe .
```

```powershell
.\dist\alveole.exe
```

Acceptez l'installation, créez un profil, ouvrez-le et connectez-vous. Pour une connexion par le navigateur, cliquez d'abord sur **Activer les liens**.

## Installer (Linux, bêta)

Avec [Go](https://go.dev/dl/) et [Claude Desktop](https://code.claude.com/docs/en/desktop-linux) installés :

```bash
go build -trimpath -ldflags "-s -w" -o dist/alveole . && ./dist/alveole install
```

Ouvrez ensuite Alvéole depuis le menu des applications. Sous Linux, les profils partagent l'icône de Claude dans le dock.

## Venir de la version PowerShell

Ses profils s'ouvrent tels quels :

```powershell
.\dist\alveole.exe --root C:\ClaudeProfiles
```

## À savoir

- N'ouvrez pas la même session dans deux Claude à la fois.
- Archivez une session partagée au lieu de la supprimer : la suppression efface sans doute la conversation partout.
- Les projets sont actualisés à l'ouverture d'un profil, pas pendant qu'il est ouvert.

Licence [MIT](LICENSE).


![Profils séparés, données fictives](docs/assets/schema-profils.svg)

> Les binaires ne sont pas encore signés. La compilation depuis les sources est la voie recommandée.
>
> Portfolio de l'auteur : https://adam.digitaladams.eu — contact : portfolio@digitaladams.eu
