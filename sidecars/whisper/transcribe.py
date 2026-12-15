#!/usr/bin/env python3
"""Transcribe a WAV to word-level JSON for CreatorsCut facts pipeline.

Usage: transcribe.py <input.wav> <output.json> [model]
Output: {"language": "en", "text": "...", "words": [{"text","start","end"}]}
Requires faster-whisper (see /tmp/wenv or project venv).
"""
import json
import subprocess
import sys

import numpy as np
from faster_whisper import WhisperModel


def decode_wav(path: str) -> np.ndarray:
    """Decode any audio file to 16kHz mono float32 via ffmpeg.

    Bypasses faster-whisper's PyAV decode path (av.open kwargs drift
    between versions); we already require ffmpeg everywhere.
    """
    import os
    ffmpeg = os.environ.get("FFMPEG", "ffmpeg")
    raw = subprocess.run(
        [ffmpeg, "-v", "error", "-i", path,
         "-f", "f32le", "-ac", "1", "-ar", "16000", "-"],
        check=True, capture_output=True,
    ).stdout
    return np.frombuffer(raw, dtype=np.float32)


def main() -> int:
    if len(sys.argv) < 3:
        print("usage: transcribe.py <in.wav> <out.json> [model]", file=sys.stderr)
        return 2
    src, dst = sys.argv[1], sys.argv[2]
    model_name = sys.argv[3] if len(sys.argv) > 3 else "small"

    model = WhisperModel(model_name, device="cpu", compute_type="int8")
    audio = decode_wav(src)
    segments, info = model.transcribe(audio, word_timestamps=True, vad_filter=True)

    words, parts = [], []
    for seg in segments:
        parts.append(seg.text.strip())
        for w in seg.words or []:
            words.append({
                "text": w.word.strip(),
                "start": round(w.start, 3),
                "end": round(w.end, 3),
            })

    with open(dst, "w") as fh:
        json.dump({
            "language": info.language,
            "text": " ".join(parts),
            "words": words,
        }, fh)
    return 0


if __name__ == "__main__":
    sys.exit(main())
