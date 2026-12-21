# Comment juger ce que produisent les machines ?

> **Dossier scientifique — mémoire de master**  
> Évaluer l’IA générative : guide critique des 10 études et de leurs controverses.

Des comptages lexicaux de ROUGE et BLEU aux oracles stochastiques pour agents LLM : guide des thèmes, conclusions empiriques et désaccords théoriques entre dix travaux (2004–2025).

**Périmètre :** évaluation du TALN, des systèmes RAG et des systèmes à base de LLM.

## Repères chiffrés

| Indicateur | Résultat | Interprétation |
|---|---:|---|
| Bascule sémantique (COCO M1) | −0,019 → 0,917 | Corrélation Pearson : BLEU face à R_BERT(idf). |
| Gain sans référence (WikiEval) | 95 % | Accord humain de RAGAS en fidélité, contre 72 % pour GPT Score et 54 % pour GPT Ranking. |
| Paradoxe RLHF (FED dialogue) | 54,3 vs 13,5 | Corrélation Spearman de GPT3-davinci-001 face à davinci-003. |
| Non-déterminisme (DroidAgent) | 1/10 vs 9/10 | Réussites sur dix exécutions identiques : GPT-3.5 face à GPT-4o. |

## Sommaire

- [Cartographie des quatre courants](#cartographie-des-quatre-courants)
- [Les dix études](#les-dix-etudes)
- [Bancs d’essai chiffrés](#bancs-dessai-chiffres)
- [Théâtre des controverses](#theatre-des-controverses)
- [Matrice de synthèse](#matrice-de-synthese)

---

# Cartographie des quatre courants

En vingt ans, l’évaluation des systèmes de génération de texte a changé quatre fois de centre de gravité. Chaque courant conteste le postulat fondamental du précédent : ce que l’on cherche à mesurer (surface, sens, véracité ou robustesse stochastique) et le rôle accordé aux références humaines.

![Matrice des quatre courants et des dix études](assets/matrice-courants.svg)

## Courant I — Surface lexicale (articles 01–02)

**Postulat :** un bon texte partage des n-grammes exacts ou des sous-séquences avec la référence humaine. Reproductible et peu coûteux, mais aveugle aux synonymes et aux inversions syntaxiques.

## Courant II — Plongements sémantiques (articles 03–04)

**Postulat :** comparer le sens via des représentations contextuelles (BERT) et un alignement géométrique (cosinus ou transport optimal WMD). Exige toujours des textes de référence.

## Courant III — Juges LLM sans référence (articles 05–07)

**Postulat :** supprimer la référence humaine grâce aux probabilités d’un LLM, à la décomposition en affirmations atomiques (RAGAS) ou aux tests métamorphiques (MetaRAG).

## Courant IV — Génie logiciel et normes (articles 08–10)

**Postulat :** une métrique isolée ne suffit jamais. La qualité dépend des buts utilisateur (AHP), de la norme ISO/IEC 25023 et d’oracles statistiques multi-exécutions face au non-déterminisme.

---

# Les dix études

## Courant I — L’ère lexicale et statistique

### 01. ROUGE : A Package for Automatic Evaluation of Summaries

**Chin-Yew Lin · ACL (2004)**

**Thèmes principaux**
- **Substitution au coût humain :** automatiser l’évaluation des résumés (cohérence, concision, couverture de contenu) en évitant les plus de 3 000 heures de jugement humain du programme DUC.
- **Quatre familles orientées rappel :** ROUGE-N (chevauchement de n-grammes), ROUGE-L (plus longue sous-séquence commune), ROUGE-W (pondération des correspondances contiguës) et ROUGE-S/SU (skip-bigrams avec ou sans unigrammes).
- **Validation par rééchantillonnage :** corrélation de Pearson sur DUC 2001, 2002 et 2003, avec intervalles de confiance calculés par bootstrap.

**Conclusions principales**
- ROUGE-2, ROUGE-L, ROUGE-W et ROUGE-S obtiennent de solides corrélations avec le jugement humain sur des résumés monodocuments de 100 mots, surtout sur DUC 2002 (295 échantillons par système contre 149 en 2001).
- Pour les titres très courts, ROUGE-1, ROUGE-L, ROUGE-W, ROUGE-SU4 et ROUGE-SU9 se démarquent.
- Dépasser 90 % de corrélation reste difficile sur les résumés multi-documents. L’exclusion des mots vides améliore généralement la corrélation et les références multiples renforcent l’accord humain.

**Détails empiriques.** Sur DUC 2001–2002 monodocument, ni le stemming ni la suppression des mots vides n’altèrent les corrélations de manière décisive, tandis que le doublement de l’échantillon en 2002 stabilise les mesures. En multi-documents, plusieurs variantes restent fiables à condition d’exclure les mots vides.

### 02. A BLEU Perspective on Text Generation: Markov vs. LSTM Models in Storytelling

**Avani Patle, Dhaaivat Patil, Pal Patel & Vaishali Kulkarni · IEEE**

**Thèmes principaux**
- **Deux architectures narratives :** récits de *Sherlock Holmes* (Kaggle), chaînes de Markov probabilistes (transitions locales mot à mot) et réseaux récurrents profonds LSTM.
- **Prisme BLEU :** scores unigramme, bigramme et trigramme pour comparer les histoires générées au texte de référence.
- **Compromis créativité/structure :** production de récits cohérents à partir d’une amorce (*seed text*).

**Conclusions principales**
- Les modèles de Markov génèrent des histoires variées et rapides, mais peinent à maintenir le sens global car le mot suivant dépend seulement de l’état immédiatement précédent.
- Les LSTM capturent les dépendances à longue portée. Une température optimale rapproche le style de l’écriture humaine, au prix d’entrées limitées et de temps d’entraînement et d’exécution élevés.
- Les auteurs plaident pour une hybridation des approches statistiques légères et du deep learning, tout en conservant BLEU comme métrique de comparaison.

**Détails techniques.** Le banc d’essai Markov teste trois ordres : unigramme, bigramme et trigramme. Les courbes BLEU sont comparées aux textes sources de Sherlock Holmes. Les approches statistiques restent rigides hors domaine tandis que les LSTM optimisés par température offrent une meilleure fluidité stylistique.

## Courant II — L’ère sémantique par plongements

### 03. BERTScore: Evaluating Text Generation with BERT

**Tianyi Zhang, Varsha Kishore, Felix Wu, Kilian Q. Weinberger & Yoav Artzi · ICLR (2020)**

**Thèmes principaux**
- **Échec de la correspondance exacte :** BLEU et ROUGE ignorent la diversité lexicale et compositionnelle qui préserve le sens.
- **Similarité par embeddings contextuels :** précision P_BERT, rappel R_BERT et score F_BERT par appariement glouton des vecteurs BERT, enrichi d’une pondération IDF pour les mots rares.
- **Validation massive et adversariale :** 363 systèmes (WMT16/17/18 en traduction, COCO 2015 en légendage) et détection de paraphrases pièges (QQP/PAWS-QQP).

**Conclusions principales**
- Sur WMT18 (Hits@1), F_BERT atteint 0,550 / 0,728 sur en↔de contre 0,415 / 0,620 pour BLEU.
- Sur COCO, R_BERT(idf) atteint une corrélation Pearson de 0,917 (M1) et 0,889 (M2), tandis que BLEU (−0,019) et ROUGE-L (0,090) sont quasi nuls.
- Sur PAWS-QQP, F_BERT(idf) atteint 0,693 sans entraînement, contre 0,351 pour des classifieurs BERT supervisés uniquement sur QQP.

**Détails et réplique à MoverScore.** Dans une étude d’ablation sur WMT17 vers l’anglais (test de Williams), l’ajout de Word Mover’s Distance (WMD) n’améliore pas BERTScore de façon cohérente. La pondération IDF améliore nettement la corrélation en légendage d’images.

### 04. MoverScore: Text Generation Evaluating with Contextualized Embeddings and Earth Mover Distance

**Wei Zhao, Maxime Peyrard, Fei Liu, Yang Gao, Christian M. Meyer & Steffen Eger · EMNLP (2019)**

**Thèmes principaux**
- **Mesurer aussi l’écart :** quantifier la déviation (union − intersection) par transport optimal (WMD / Earth Mover’s Distance).
- **Granularité et consolidation :** variantes mot (*word mover*) et phrase (*sentence mover*), consolidation des couches BERT par *p-means* ou *routing*, et affinage sur MNLI, QNLI et QQP.
- **Généralisation multi-tâches :** traduction, résumé (TAC 2008/2009), légendage et data-to-text (BAGEL, SFHOTEL).

**Conclusions principales**
- MoverScore (alignement souple WMD) surpasse marginalement BERTScore (alignement dur) : en traduction, moyenne de 74,3, soit +2,4 points devant BERTScore et +5,8 points devant la meilleure métrique supervisée.
- L’affinage de BERT sur MNLI apporte +1,8 point en moyenne sur sept paires de langues ; les unigrammes surpassent légèrement les bigrammes.
- Les auteurs appellent à s’affranchir des références humaines coûteuses pour juger directement à partir du texte source, annonçant le courant suivant.

## Courant III — Supprimer la référence humaine grâce aux LLM

### 05. GPTScore: Evaluate as You Desire

**Fu et al. (2023)**

**Thèmes principaux**
- **Évaluation par probabilité :** exploitation des log-probabilités conditionnelles d’un modèle génératif pré-entraîné, guidé par instructions et exemples (*in-context demonstrations*).
- **Métriques sur mesure :** 22 aspects de qualité sans entraînement spécifique, avec source et référence optionnelles.
- **Limite d’accès :** la méthode nécessite l’accès aux probabilités des jetons.

**Conclusions principales**
- Le modèle peut assigner des probabilités plus élevées aux textes jugés de meilleure qualité selon une instruction et un aspect.
- Paradoxe RLHF : davinci-003 obtient une corrélation Spearman de 13,5 en dialogue contre 54,3 pour davinci-001 ; l’alignement humain peut dégrader le scoreur probabiliste.

### 06. RAGAS: Automated Evaluation of Retrieval Augmented Generation

**Es et al. · EACL (2024)**

**Thèmes principaux**
- **Évaluation RAG sans référence :** fidélité, pertinence de la réponse et pertinence du contexte.
- **Décomposition atomique :** extraction d’affirmations vérifiables, rétro-génération de questions et format JSON structuré.
- **Comparaison humaine :** évaluation sur WikiEval.

**Conclusions principales**
- Accord humain en fidélité : 0,95 pour RAGAS, 0,72 pour GPT Score (note directe 0–10) et 0,54 pour GPT Ranking.
- Pertinence de la réponse : 0,78 pour RAGAS, 0,52 pour GPT Score et 0,40 pour GPT Ranking.
- Pertinence du contexte : 0,70 pour RAGAS, 0,63 pour GPT Score et 0,52 pour GPT Ranking. Les contextes longs restent difficiles.

### 07. MetaRAG: Metamorphic Testing Framework for Hallucination Detection in RAG

**Channdeth et al.**

**Thèmes principaux**
- **Tests métamorphiques :** perturbations contrôlées pour détecter les hallucinations dans les systèmes RAG.
- **Localisation des factoïdes :** identifier les affirmations problématiques plutôt que produire seulement une note globale.
- **Équité et risques :** garde-fous sensibles aux populations et domaines sensibles.

**Limites discutées dans le dossier :** données privées, latence, approche textuelle et seuils fixes. La localisation par factoïde est présentée comme un complément aux évaluations RAG sans référence.

## Courant IV — Systèmes vivants, normes et génie logiciel

### 08. Evaluating Quality of Chatbots and Intelligent Conversational Agents

**Nicole Radziwill & Morgan Benton · (2017)**

**Thèmes principaux**
- **Revue critique de sept approches (2002–2016) :** PARADISE (Vetter), limites de Précision/Rappel/F1 (Goh), grilles linguistiques (Coniam), critères ordinaux de Kuligowska, modèle affectif de Meira & Canuto et approche Goal-Question-Metric de Kaleem.
- **Synthèse par AHP :** cadre composite reposant sur l’Analytic Hierarchy Process (Saaty) pour arbitrer entre critères hétérogènes.
- **Décentrage de l’imitation humaine :** un chatbot ne doit pas nécessairement chercher à paraître humain.

**Conclusions principales**
- Les attributs sont suggestifs, jamais prescriptifs : chaque système priorise des attributs distincts selon ses objectifs et son cycle de vie.
- Précision, Rappel et F1 saisissent mal l’utilité subjective d’une réponse et l’évolution des bases de connaissances.
- L’évaluation doit intégrer la cohésion et le couplage logiciel, mais aussi la confiance, le plaisir, le naturel et la réduction de la frustration.

**Synthèse des sept cadres recensés.** Vetter (2002, PARADISE) maximise satisfaction et succès tout en minimisant le coût ; Goh et al. (2007) dénoncent les limites de F1 ; Košir (2013) recommande l’évaluation subjective itérative multi-évaluateurs ; Coniam (2014) constate que la correction grammaticale de base est acquise ; Kuligowska (2015) note dix attributs sur une échelle de 1 à 5 ; Meira & Canuto (2015) séparent architecture et affectivité ; Kaleem et al. (2016) adaptent GQM aux objectifs de chaque agent.

### 09. Measuring the Quality of Generative AI Systems (ISO/IEC 25023)

**L. Yu et al. · Information and Software Technology, vol. 186 (2025)**

**Thèmes principaux**
- **Cartographie normative :** revue systématique recensant 28 métriques (BLEU, METEOR, BERTScore, MoverScore, FActScore, TRUE, MAUVE, PASS@k, CodeBLEU) et les alignant sur quatre piliers de la norme ISO/IEC 25023 : utilisabilité, fiabilité, pertinence fonctionnelle et maintenabilité.
- **Gestion des risques industriels :** relier les métriques aux risques concrets (inexactitudes, biais, non-conformité logicielle).
- **Processus en quatre étapes :** contexte industriel → prompts de test → génération → application hybride de métriques et jeux de référence.

**Conclusions principales**
- La littérature publie des métriques (« exactitude », « pertinence ») sans toujours les définir rigoureusement ni les raccorder aux standards qualité.
- Aucune famille ne suffit seule : l’évaluation humaine capte le contexte métier mais reste biaisée ; l’automatisation passe à l’échelle mais dépend des jeux de données ; l’IA-juge s’adapte mais alourdit le déploiement et le calcul.
- Le cadre décisionnel guide le choix combiné des méthodes selon les exigences industrielles.

**Topologie des 28 métriques recensées.** BLEU (12 articles), METEOR (8), F1Score (5), BERTScore (5), Précision/Rappel (3), BLEURT (2), YiSi (2), Code_eval (2), ainsi que des métriques de factualité (TRUE, FActScore, QAGS), de proximité humaine (MAUVE), d’alignement sémantique (MoverScore, COMET, FrugalScore) et de code (PASS@k, CodeBLEU).

### 10. Challenges in Testing Large Language Model Based Software: A Faceted Taxonomy

**Felix Dobslaw, Robert Feldt & Juyeon Yoon · ACM (2025)**

**Thèmes principaux**
- **Taxonomie à quatre facettes :** System Under Test, Goal, Oracles et Inputs ; opposition entre oracles atomiques (un tirage) et agrégés (répétitions multiples).
- **Audit de six frameworks :** Opik, DeepEval, RAGAs, Promptfoo, Phoenix et Giskard.
- **Étude DroidAgent :** dix exécutions répétées comparant GPT-3.5-turbo et GPT-4o sur un agent mobile.

**Conclusions principales**
- Les outils privilégient les oracles atomiques et ne proposent pas d’agrégation statistique intra-configuration, d’intervalles de confiance ou d’analyse de variance. Une graine aléatoire fixe ne résout pas le non-déterminisme, même à temperature = 0.
- Sur dix runs identiques, GPT-3.5 échoue neuf fois sur dix, tandis que GPT-4o réussit neuf fois sur dix.
- La conformité n’est plus binaire : l’exactitude doit être considérée comme une distribution de résultats qui évolue avec les prompts, les modèles et l’expertise métier.

**Détails de l’audit.** Les six outils savent synthétiser des entrées et exécuter des vérifications atomiques, mais aucun ne mesure la couverture de l’espace d’entrée sémantique ni la variance statistique d’une même configuration répétée. Les graphes de connaissances de RAGAS ou le ConversationSimulator de DeepEval illustrent également le brouillage entre test en développement et surveillance en production.

---

# Bancs d’essai chiffrés

Les valeurs ci-dessous sont celles des trois jeux de résultats du graphique interactif d’origine. Elles sont présentées en tableaux pour rester consultables dans une documentation statique.

## 1. Surface vs BERTScore — COCO et PAWS-QQP

| Métrique | COCO M1 (Pearson) | COCO M2 (Pearson) | PAWS-QQP (sans entraînement) |
|---|---:|---:|---:|
| BLEU | −0,019 | −0,005 | 0,527 |
| ROUGE-L | 0,090 | 0,096 | 0,536 |
| METEOR | 0,606 | 0,594 | 0,532 |
| BERTScore (F_BERT / idf) | 0,917 | 0,889 | 0,693 |

**Lecture critique — Pourquoi BLEU s’effondre à −0,019.** Sur COCO Captioning, les légendes humaines valides utilisent des formulations lexicales variées. Les métriques par n-grammes exacts perdent leur corrélation avec les juges humains, tandis que R_BERT(idf) atteint 0,917 sur M1. Sur PAWS-QQP, F_BERT(idf) (0,693) dépasse un BERT supervisé entraîné sur QQP (0,351).

Source : Zhang et al. (2020), Tableau 5 et évaluation adversariale PAWS-QQP.

## 2. RAGAS vs GPT Score et GPT Ranking — WikiEval

| Dimension | RAGAS | GPT Score | GPT Ranking |
|---|---:|---:|---:|
| Fidélité (Faithfulness) | 0,95 | 0,72 | 0,54 |
| Pertinence réponse | 0,78 | 0,52 | 0,40 |
| Pertinence contexte | 0,70 | 0,63 | 0,52 |

**Lecture critique — La décomposition bat le jugement global.** En fragmentant la réponse en affirmations élémentaires vérifiables puis en rétro-générant des questions en JSON structuré, RAGAS atteint 0,95 en fidélité et 0,78 en pertinence. Le tri des phrases sur contextes longs (0,70) reste difficile.

Source : Es et al. (2024), Tableau 4 sur WikiEval (50 pages post-2022).

## 3. Choc du RLHF et variance agentique

| Indicateur | davinci-001 / GPT-4o | davinci-003 (RLHF) / GPT-3.5 | DynaEval / GPT3-c01 |
|---|---:|---:|---:|
| FED Dialogue (Spearman ×100) | 54,3 | 13,5 | 39,8 |
| FED Turn (Spearman ×100) | 38,3 | 32,8 | 25,4 |
| DroidAgent (% succès sur 10 runs) | 90,0 | 10,0 | 0 |

**Lecture critique — Deux alertes sur les LLM modernes.** Fu et al. (Tableau 6) observent que davinci-003 chute à 13,5 en évaluation dialogique contre 54,3 pour davinci-001. Dobslaw et al. montrent que GPT-3.5 ne réussit que 10 % du temps contre 90 % pour GPT-4o sur dix exécutions identiques. Tester un seul tirage peut masquer la fragilité d’un agent.

Sources : Fu et al. (2023), Tableau 6 ; Dobslaw, Feldt & Yoon (2025), Tableau 2.

---

# Théâtre des controverses

Cinq désaccords frontaux entre auteurs et courants. La littérature ne décrit pas un progrès linéaire et consensuel : les travaux discutent la validité des métriques lexicales, la géométrie des embeddings, l’accès aux probabilités, la variance des juges et la définition même de la qualité.

## Controverse 01 — Surface lexicale vs sens contextuel

### Thèse A — Lin (2004) · Patle, Patil, Patel & Kulkarni

**Le comptage de n-grammes est rapide, fiable et suffisant**

> « ROUGE-2, ROUGE-L, ROUGE-W et ROUGE-S offrent une excellente corrélation avec le jugement humain sur les résumés monodocuments tout en évitant 3 000 heures d’effort manuel. »

Pour Lin (2004) comme pour Patle et al., l’objectif premier est d’industrialiser l’évaluation avec une métrique déterministe et peu coûteuse. Sur des tâches structurées à références multiples (DUC 2002) ou pour comparer des générateurs narratifs (Markov vs LSTM sur Sherlock Holmes), la co-occurrence lexicale fournit un signal objectif reproductible.

### Réplique B — Zhang et al. (2020) · Zhao et al. (2019)

**La surface ignore la sémantique et échoue sur les paraphrases**

> « BLEU et ROUGE échouent à rendre compte de la diversité lexicale et compositionnelle qui préserve pourtant le sens. »

Zhang et al. montrent que BLEU (−0,019) et ROUGE-L (0,090) perdent toute validité sur COCO Captioning et se font piéger par les inversions de mots sur PAWS-QQP (0,527 contre 0,693 pour F_BERT(idf)). Zhao et al. ajoutent qu’une bonne mesure doit quantifier la distance sémantique de déviation, hors de portée du simple comptage.

**Arbitrage.** Le courant II invalide l’usage exclusif de BLEU et ROUGE sur les tâches ouvertes ou paraphrastiques. Toutefois, comme le relève Yu et al. (2025), BLEU (cité dans 12 études) et ROUGE restent des repères rapides pour des textes très contraints ou syntaxiques (CodeBLEU), à condition de ne pas les confondre avec une mesure de vérité sémantique.

## Controverse 02 — Alignement dur vs transport optimal WMD

### Thèse A — Zhao, Peyrard, Liu, Gao, Meyer & Eger (2019)

**L’alignement souple par Earth Mover’s Distance (WMD) capte mieux la déviation**

> « L’alignement souple (MoverScore) surpasse marginalement l’alignement dur (BERTScore) : +2,4 points en moyenne sur la traduction automatique. »

Pour Zhao et al., comparer deux textes ne se résume pas à leur intersection sémantique. Le transport optimal (WMD) couplé à l’affinage de BERT sur MNLI (+1,8 point) pénalise explicitement l’information manquante ou déviante, permettant à MoverScore d’atteindre 74,3 en moyenne sur WMT17.

### Réplique B — Zhang et al. (2020, Tableau 9)

**L’ajout de WMD n’apporte pas de gain cohérent sur BERTScore**

> « Nous observons dans notre étude d’ablation sur WMT17 que l’utilisation de WMD n’améliore pas BERTScore de façon constante. »

Zhang et al. testent MoverScore contre BERTScore sous test de significativité de Williams sur WMT17 et concluent que le transport optimal, plus lourd, ne garantit pas une meilleure corrélation humaine que l’appariement glouton cosinus pondéré par IDF.

**Arbitrage.** L’écart entre les méthodes dépend du pré-entraînement (MNLI favorise MoverScore) et de la pondération des mots rares (IDF améliore BERTScore en légendage). Ce débat souligne les limites des métriques dépendantes d’une référence fixe.

## Controverse 03 — Log-probs, RLHF, RAGAS et MetaRAG

### Thèse A — Fu, Ng, Jiang & Liu (2023)

**La probabilité conditionnelle autorégressive suffit à tout évaluer**

> « Un modèle génératif pré-entraîné assigne une probabilité plus élevée aux textes de qualité suivant une instruction de tâche et une définition d’aspect. »

Fu et al. exploitent les log-probabilités de GPT-3 avec instructions et démonstrations pour noter 22 aspects sur mesure sans entraînement. Mais davinci-003 (RLHF) chute à 13,5 contre 54,3 pour davinci-001 sur le dialogue.

### Réplique B — Es et al. (2024) · Channdeth et al.

**Les API fermées bloquent les log-probs, et le score direct manque de précision**

> « Les modèles fermés comme ChatGPT ou GPT-4 ne donnent pas accès aux probabilités des jetons, et demander directement une note échoue face à la décomposition en énoncés. »

GPT Score (0,72) et GPT Ranking (0,54) sont battus par l’extraction d’énoncés atomiques en JSON (0,95 en fidélité). MetaRAG ajoute qu’en boîte noire, une perturbation métamorphique localisant chaque factoïde permet des garde-fous sensibles à l’identité, notamment en santé, droit du travail et migration.

**Arbitrage.** GPTScore recule face à la fermeture des API et aux distorsions du RLHF. RAGAS s’impose pour l’évaluation RAG courante, tandis que MetaRAG devient pertinent lorsque les conséquences d’une hallucination touchent aux droits ou à la sécurité.

## Controverse 04 — Oracle atomique vs variance stochastique

### Thèse A — RAGAS, GPTScore et audit de six frameworks

**Une exécution par test en JSON ou à température zéro suffit**

> « L’usage d’un format JSON structuré rend les scores nettement plus cohérents entre deux exécutions successives. »

Dans RAGAS comme dans Opik, DeepEval, RAGAs, Promptfoo, Phoenix et Giskard, chaque cas est évalué par un oracle atomique sur une exécution unique. L’instabilité est traitée comme un bruit à contenir par le formatage JSON ou le réglage déterministe.

### Réplique B — Dobslaw, Feldt & Yoon (2025) · Yu et al. (2025)

**Le déterminisme des LLM est un mythe ; il faut des distributions et des normes ISO**

> « Même avec temperature = 0, des requêtes répétées produisent des sorties incohérentes. L’exactitude doit être vue comme une distribution de résultats, non une propriété binaire. »

Dobslaw et al. montrent que GPT-3.5 échoue neuf fois sur dix sur la même tâche, là où GPT-4o réussit neuf fois sur dix. Yu et al. ajoutent que les scores doivent être encadrés par ISO/IEC 25023 et complétés par des experts humains.

**Arbitrage.** Réduire la variance syntaxique par JSON ne supprime pas la stochasticité comportementale. L’ingénierie LLM mature impose des oracles agrégés (multi-runs, intervalles de confiance) et une triangulation entre métriques automatisées, jugement humain et gestion des risques industriels.

## Controverse 05 — Métrique universelle vs qualité située

### Thèse A — Zhang et al. · Fu et al. · Lin

**Un cadre unifié peut noter la qualité textuelle à travers des benchmarks standardisés**

> « GPTScore permet de forger avec souplesse une métrique couvrant 22 aspects sur 37 jeux de données sans apprentissage. »

La tradition du TALN cherche des mesures comparables entre traduction, résumé, légendage et dialogue, en alignant les scores automatisés sur des jugements humains génériques (fluidité, cohérence, pertinence).

### Réplique B — Radziwill & Benton (2017) · Kaleem et al. · Meira & Canuto

**Aucune liste d’attributs n’est prescriptive ; l’affect, l’architecture et le but priment**

> « La liste des attributs de qualité issue de la littérature est suggestive, non prescriptive. Chaque chatbot priorise des critères différents selon ses buts. »

Radziwill & Benton rappellent que Précision, Rappel et F1 échouent lorsque l’utilité devient subjective ; un agent n’a pas à imiter l’humain, et la qualité englobe cohésion logicielle, confiance, plaisir et réduction de la frustration. Une pondération AHP spécifique au projet est nécessaire.

**Arbitrage.** BERTScore et RAGAS mesurent la qualité d’une réponse isolée, pas celle d’un système conversationnel en situation. L’approche AHP de Radziwill et le cadre ISO/IEC 25023 de Yu replacent les métriques automatiques comme indicateurs subordonnés aux buts métier.

---

# Matrice de synthèse

| # | Étude & auteurs | Courant | Référence requise | Mécanisme central | Limite / point contesté |
|---|---|---|---|---|---|
| 01 | **ROUGE** — Lin (2004, ACL) | I · Lexique | Oui (1 ou +) | Rappel de n-grammes, LCS (ROUGE-L) et skip-bigrams | Aveugle aux synonymes ; plafonne en multi-documents |
| 02 | **Markov vs LSTM (BLEU)** — Patle, Patil, Patel & Kulkarni | I · Lexique | Oui (Sherlock) | BLEU sur transitions Markov vs dépendances LSTM | BLEU néglige la cohérence narrative ; LSTM coûteux |
| 03 | **BERTScore** — Zhang et al. (2020, ICLR) | II · Plongements | Oui | Appariement glouton cosinus BERT pondéré par IDF | Exige une référence ; conteste l’utilité du WMD |
| 04 | **MoverScore** — Zhao et al. (2019, EMNLP) | II · Plongements | Oui | Embeddings BERT (MNLI) + Earth Mover’s Distance | Coût de transport ; supériorité sur BERTScore contestée |
| 05 | **GPTScore** — Fu et al. (2023) | III · LLM-juge | Optionnelle (source/référence) | Log-probabilité conditionnelle + instructions et few-shot | Exige les log-probs ; dégradé par le RLHF |
| 06 | **RAGAS** — Es et al. (2024, EACL) | III · LLM-juge | Non | Fidélité (énoncés), pertinence réponse et contexte en JSON | Faiblesse sur longs contextes (0,70) ; oracle atomique |
| 07 | **MetaRAG** — Channdeth et al. | III · LLM-juge | Non | Tests métamorphiques + localisation factoïdes et équité | Données privées, latence, texte seul, seuils fixes |
| 08 | **Qualité des chatbots** — Radziwill & Benton (2017) | IV · Systémique | Non (AHP) | Synthèse multicritères AHP (architecture + affectivité) | Non automatisé ; refuse toute grille universelle fixe |
| 09 | **Mesurer l’IA générative** — Yu et al. (2025, IST) | IV · Systémique | Hybride | 28 métriques mappées sur ISO/IEC 25023 + revue humaine | Synthèse qualitative sans mesure empirique directe |
| 10 | **Taxonomie tests LLM** — Dobslaw, Feldt & Yoon (2025) | IV · Systémique | Variable | Oracles agrégés multi-runs & taxonomie à quatre facettes | Coût multi-exécutions ; couverture sémantique ouverte |

## Note bibliographique et méthodologique

Toutes les données chiffrées, corrélations et citations de ce guide proviennent des dix documents sources étudiés : Lin (ACL 2004, ROUGE), Patle et al. (IEEE, Markov vs LSTM/BLEU), Zhao et al. (EMNLP 2019, MoverScore), Zhang et al. (ICLR 2020, BERTScore), Radziwill & Benton (2017, Chatbot Quality/AHP), Fu et al. (2023, GPTScore), Es et al. (EACL 2024, RAGAS), Channdeth et al. (MetaRAG), Yu et al. (Information and Software Technology 2025, ISO/IEC 25023) et Dobslaw, Feldt & Yoon (ACM 2025, LLM Testing Taxonomy).

Les chiffres et interprétations sont reproduits tels qu’ils figurent dans le HTML transmis ; ils n’ont pas fait l’objet d’une vérification indépendante des publications originales.
