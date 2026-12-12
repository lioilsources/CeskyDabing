"""Score ASR results against the subtitles of the episode.

Usage: python3 score.py <ref.srt> <clip start, s> <clip length, s> <result.json>...
Reads the output of asr_bench.py and segments.json of worker asr. Subtitles are not
verbatim, so the WER only ranks the systems. Their constant offset is removed (median).
"""

import json
import re
import statistics
import sys


def norm(text: str) -> list[str]:
    return [w for w in (re.sub(r"[^a-z0-9']", "", p.lower()) for p in re.split(r"[\s\-]+", text)) if w]


def seconds(stamp: str) -> float:
    h, m, s = stamp.strip().replace(",", ".").split(":")
    return int(h) * 3600 + int(m) * 60 + float(s)


def load_cues(path: str, start: float, length: float) -> list[tuple[float, float, list[str]]]:
    cues = []
    for block in re.split(r"\n\s*\n", open(path).read().strip()):
        lines = block.split("\n")
        s, e = (seconds(x) - start for x in lines[1].split("-->"))
        text = re.sub(r"<[^>]+>|\{[^}]*\}", "", "\n".join(lines[2:]))
        text = re.sub(r"\[[^\]]*\]|\([^)]*\)|\*[^*]*\*|♪[^♪]*♪", " ", text)  # sounds and songs
        text = re.sub(r"(?m)^[-\s]*[A-Za-z .']{2,25}:", "", text)  # speaker labels
        if e > 0 and s < length:
            cues.append((s, e, norm(text)))
    return cues


def load_words(path: str) -> list[tuple[str, float, float]]:
    d = json.load(open(path))
    if "segments" in d:
        words = [(w["word"], w.get("start"), w.get("end")) for s in d["segments"] for w in s["words"]]
    else:
        words = [(w["w"], w["s"], w["e"]) for w in d["words"]]
    return [(p, s, e) for w, s, e in words for p in norm(w)]


def align(a: list[str], b: list[str]) -> tuple[int, list[tuple[int, int]]]:
    """Edit distance and the pairs of matching indices."""
    d = [[i + j if i * j == 0 else 0 for j in range(len(b) + 1)] for i in range(len(a) + 1)]
    for i in range(1, len(a) + 1):
        for j in range(1, len(b) + 1):
            d[i][j] = min(d[i - 1][j] + 1, d[i][j - 1] + 1, d[i - 1][j - 1] + (a[i - 1] != b[j - 1]))
    i, j, pairs = len(a), len(b), []
    while i and j:
        if d[i][j] == d[i - 1][j - 1] + (a[i - 1] != b[j - 1]):
            i, j = i - 1, j - 1
            if a[i] == b[j]:
                pairs.append((i, j))
        elif d[i][j] == d[i - 1][j] + 1:
            i -= 1
        else:
            j -= 1
    return d[len(a)][len(b)], pairs


def main() -> None:
    cues = load_cues(sys.argv[1], float(sys.argv[2]), float(sys.argv[3]))
    ref = [(w, c) for c in cues for w in c[2]]
    for path in sys.argv[4:]:
        hyp = load_words(path)
        errors, pairs = align([w for w, _ in ref], [w for w, _, _ in hyp])
        pairs = [(ref[i][1], hyp[j]) for i, j in pairs if hyp[j][1] is not None and hyp[j][2] is not None]
        offset = statistics.median((h[1] + h[2] - c[0] - c[1]) / 2 for c, h in pairs)
        out = [max(c[0] + offset - h[1], h[2] - c[1] - offset, 0) for c, h in pairs]
        print(f"{path}: WER {100 * errors / len(ref):.1f} % of {len(ref)} words, subtitle offset {offset:+.2f} s, "
              f"outside the cue by >1 s: {sum(o > 1 for o in out)}, >3 s: {sum(o > 3 for o in out)} of {len(out)}")


if __name__ == "__main__":
    main()
