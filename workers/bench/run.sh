#!/usr/bin/env bash
# ASR benchmark on SPARK in the image dabing/asr: WhisperX vs Cohere Transcribe 2.0. Runs as a spark-broker job:
#   sparkctl run dabing tts 30 "cd ~/deploy/CeskyDabing && workers/bench/run.sh" "dabing: asr bench"
# Input: scratch/bench/clip.wav (16 kHz mono). Output: scratch/bench/<system>.json.
set -uo pipefail
cd "$(dirname "$0")/../.."
if [[ -f .env ]]; then set -a; . ./.env; set +a; fi
data=$PWD/scratch/bench
SYSTEMS=${SYSTEMS:-"whisper cohere:CohereLabs/cohere-transcribe-2.0 cohere:CohereLabs/cohere-transcribe-2.0-nano"}
ok=0; failed=0
for s in $SYSTEMS; do
  name=${s##*/}; name=${name#cohere:}
  docker run --rm --gpus all --user "$(id -u):$(id -g)" -e HOME=/tmp -e HF_HOME=/models/hf \
    -e HF_TOKEN="${HF_TOKEN:-}" -e TORCHDYNAMO_DISABLE=1 \
    -v "$PWD/models:/models" -v "$data:/data" -v "$PWD/workers/bench/asr_bench.py:/bench/asr_bench.py:ro" \
    dabing/asr:latest python3 /bench/asr_bench.py "$s" /data/clip.wav "/data/$name.json" 2>"$data/$name.err" | tail -1
  if [[ -f "$data/$name.json" ]] && ! grep -q '"error"' "$data/$name.json"; then ok=$((ok+1)); else failed=$((failed+1)); fi
done
echo "{\"models\":{\"ok\":$ok,\"failed\":$failed}}"
