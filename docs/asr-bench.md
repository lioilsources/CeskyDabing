# Přepis: Cohere Transcribe 2.0 vs. Whisper

12. 12. 2026 na SPARKu (GB10), úlohy brokeru 1212-324 a 1212-325. Vstup: 5 minut oddělených
hlasů (`vocals.wav`) kresleného seriálu v angličtině, reference jsou titulky z MKV.

| | Whisper large-v3 | Cohere 2.0 (2B) | Cohere 2.0 nano |
|---|---|---|---|
| zařízení | CPU int8 (CTranslate2 bez CUDA) | GPU bf16 | GPU bf16 |
| přepis 5 min zvuku | 113 s | 2,4 s | 1,6 s |
| WER proti titulkům | 19,9 % | **13,7 %** | 17,3 % |
| slova mimo titulek o > 1 s | 41 | 9 | 4 |
| slova mimo titulek o > 3 s | 29 | 1 | 0 |

Titulky nejsou doslovné, WER tedy slouží jen k pořadí. Stálý posun titulků (−1,5 s) je odečtený.

**Rozhodnutí:** worker `asr` má výchozí backend `cohere` (2B). `ASR_BACKEND=whisperx` je záloha.
Mluvčí dál určuje pyannote.

## Celý soubor (24 min) přes worker

- Přepis 6 s, s diarizací, embeddingy a F0 99 s. 346 segmentů, nejdelší 11,6 s, 11 mluvčích,
  7 segmentů bez mluvčího.
- Špička paměti na GPU 12 GiB → `mem_gib: 16` pro doplněk `dabing-asr`.
- WER 24,0 %. Z 334 chyb je zhruba 145 text písniček, který se do reference nepočítá.
  Písničky se tedy přepíšou jako dialog; překlad a syntéza je musí umět vynechat.

## Zopakování

`workers/bench/run.sh` na SPARKu přes broker (příkaz je v hlavičce), pak `workers/bench/score.py`.
