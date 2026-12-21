# Documentation du mémoire

Le site statique est construit avec MkDocs Material. Il est isolé du reste du dépôt : MkDocs lit exclusivement `docs/memoire/` et GitHub Pages reçoit exclusivement `site/memoire/`.

## Prévisualisation locale

```bash
python -m venv .venv
source .venv/bin/activate  # Windows : .venv\Scripts\activate
pip install -r requirements-docs.txt
mkdocs serve
```

Ouvrir http://127.0.0.1:8000.

## Construction

```bash
mkdocs build --strict
```

Le résultat est écrit dans `site/memoire/`. Les autres fichiers de `docs/` ne sont pas inclus.

## Publication

Dans GitHub : **Settings → Pages → Build and deployment → Source : GitHub Actions**.

URL attendue : https://rboucheron.github.io/ai-labs/

Le workflow ne se déclenche que sur les changements relatifs au dossier du mémoire et à sa configuration.

## Fidélité à la source

Le texte, les dix fiches, les chiffres et les cinq controverses sont issus du HTML transmis. La matrice SVG originale est conservée. Les graphiques Chart.js interactifs sont transposés en tableaux accessibles contenant leurs séries de données.
