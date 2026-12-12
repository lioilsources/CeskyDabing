"""ASR benchmark: WhisperX (as worker asr runs it) vs Cohere Transcribe 2.0.

Runs inside the image dabing/asr on SPARK (a spark-broker job, see run.sh).
Usage: python3 asr_bench.py <whisper|cohere:<hf model id>> <clip.wav> <out.json>
Writes {"system", "device", "load_s", "elapsed_s", "audio_s", "text", "words": [{w, s, e}], "error"}.
"""

import json
import sys
import time
import traceback

import soundfile as sf


def whisper(path: str) -> dict:
    import torch
    import whisperx

    import ctranslate2

    dev = "cuda" if ctranslate2.get_cuda_device_count() > 0 else "cpu"
    t0 = time.monotonic()
    model = whisperx.load_model("large-v3", dev, compute_type="float16" if dev == "cuda" else "int8", language="en")
    align, meta = whisperx.load_align_model(language_code="en", device="cuda" if torch.cuda.is_available() else "cpu")
    load = time.monotonic() - t0

    audio = whisperx.load_audio(path)
    t0 = time.monotonic()
    res = model.transcribe(audio, batch_size=16, language="en")
    t_asr = time.monotonic() - t0
    res = whisperx.align(res["segments"], align, meta, audio, "cuda" if torch.cuda.is_available() else "cpu",
                         return_char_alignments=False)
    elapsed = time.monotonic() - t0
    words = [{"w": w["word"], "s": w.get("start"), "e": w.get("end")} for s in res["segments"] for w in s.get("words", [])]
    return {"device": f"whisper={dev}, align=cuda", "load_s": load, "elapsed_s": elapsed, "asr_only_s": t_asr,
            "text": " ".join(s["text"].strip() for s in res["segments"]), "words": words}


def cohere(model_id: str, path: str) -> dict:
    import torch
    from transformers import AutoModelForSpeechSeq2Seq, AutoProcessor

    t0 = time.monotonic()
    processor = AutoProcessor.from_pretrained(model_id)
    model = AutoModelForSpeechSeq2Seq.from_pretrained(model_id, dtype=torch.bfloat16).to("cuda").eval()
    load = time.monotonic() - t0

    audio, sr = sf.read(path, dtype="float32")
    assert sr == 16000, sr
    t0 = time.monotonic()
    inputs = processor.apply_transcription_request(audio, sampling_rate=sr, language="en")
    inputs = inputs.to(model.device, dtype=model.dtype)
    with torch.inference_mode():
        out = model.generate(**inputs, return_alignment_logits=True)
    t_asr = time.monotonic() - t0
    text = processor.decode(out.sequences, skip_special_tokens=True, audio_chunk_index=inputs["audio_chunk_index"])
    text = text[0] if isinstance(text, list) else text
    res = {"device": "cuda bf16", "load_s": load, "asr_only_s": t_asr, "text": text, "words": []}
    try:
        per_chunk = processor.decode(out.sequences, skip_special_tokens=True)
        ts = processor.align_word_timestamps(per_chunk, out.alignment_logits, inputs["attention_mask"],
                                             language="en", audio_chunk_index=inputs["audio_chunk_index"])
        ts = ts[0] if isinstance(ts, list) else ts
        res["words"] = [{"w": c["text"], "s": c["timestamp"][0], "e": c["timestamp"][1]} for c in ts["chunks"]]
    except Exception as e:  # keep the transcript even if alignment fails
        res["align_error"] = f"{type(e).__name__}: {e}"
    res["elapsed_s"] = time.monotonic() - t0
    return res


def main() -> None:
    system, path, out = sys.argv[1:4]
    res = {"system": system, "audio_s": len(sf.read(path, dtype="float32")[0]) / 16000}
    try:
        res.update(whisper(path) if system == "whisper" else cohere(system.split(":", 1)[1], path))
    except Exception as e:
        res["error"] = f"{type(e).__name__}: {e}"
        traceback.print_exc()
    json.dump(res, open(out, "w"), ensure_ascii=False, indent=1)
    print(json.dumps({k: v for k, v in res.items() if k not in ("text", "words")}))


if __name__ == "__main__":
    main()
