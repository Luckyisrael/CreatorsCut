#!/usr/bin/env python3
"""Media analysis sidecar for CreatorsCut: VAD + face track.

Usage: media_analyze.py <video> <audio_16k.wav> <out.json> [models_dir]

Emits JSON:
{
  "voice":  [{"start": s, "end": e}],          # silero VAD speech segments
  "face":   {"fps": 2.0, "samples": [{"t","bbox":{"x","y","w","h"},"confidence"}]}
}
Bbox coords are normalized 0..1 of frame.
"""
import json
import os
import sys

import cv2
import numpy as np
import onnxruntime as ort

SR = 16000
WIN = 256          # 16ms windows @16kHz (silero v8 layout)
STATE = 128        # silero hidden state size (h and c each 64*2? see below)
FACE_EVERY_N = 15  # sample every N frames (~2fps at 30fps)
FACE_SCORE = 0.6


def vad_segments(wav_path: str, model_path: str) -> list:
    data = ort.InferenceSession(model_path)
    inp = data.get_inputs()[0].name
    # silero v8 onnx: input[batch,seq], state[2,batch,128], sr scalar;
    # outputs prob[batch,1], stateN[2,batch,128]
    state = np.zeros((2, 1, 128), dtype=np.float32)
    sr = np.array(SR, dtype=np.int64)

    # decode via ffmpeg to raw f32 (avoids soundfile dependency)
    import subprocess
    ffmpeg = os.environ.get("FFMPEG", "ffmpeg")
    raw = subprocess.run(
        [ffmpeg, "-v", "error", "-i", wav_path, "-f", "f32le",
         "-ac", "1", "-ar", str(SR), "-"],
        check=True, capture_output=True).stdout
    audio = np.frombuffer(raw, dtype=np.float32)

    probs = []
    for i in range(0, len(audio) - WIN + 1, WIN):
        win = audio[i:i + WIN].reshape(1, -1)
        out = data.run(None, {inp: win, "state": state, "sr": sr})
        prob = float(out[0].reshape(-1)[0])
        state = out[1]
        probs.append((i / SR, prob))

    # speech where prob > 0.5, bridged gaps < 0.3s, min 0.15s
    segs, start = [], None
    last_t = 0.0
    for t, p in probs:
        if p > 0.5 and start is None:
            start = t
        elif p <= 0.5 and start is not None:
            if t - start >= 0.15:
                segs.append({"start": round(start, 3), "end": round(t, 3)})
            start = None
        last_t = t
    if start is not None:
        segs.append({"start": round(start, 3), "end": round(last_t + WIN / SR, 3)})
    # merge close segments
    merged = []
    for s in segs:
        if merged and s["start"] - merged[-1]["end"] < 0.3:
            merged[-1]["end"] = s["end"]
        else:
            merged.append(s)
    return merged


def face_track(video_path: str, model_path: str) -> dict:
    cap = cv2.VideoCapture(video_path)
    if not cap.isOpened():
        return {"fps": 2.0, "samples": []}
    fps = cap.get(cv2.CAP_PROP_FPS) or 30.0
    w = int(cap.get(cv2.CAP_PROP_FRAME_WIDTH))
    h = int(cap.get(cv2.CAP_PROP_FRAME_HEIGHT))
    detector = cv2.FaceDetectorYN.create(model_path, "", (w, h), FACE_SCORE)

    samples, idx = [], 0
    while True:
        ok, frame = cap.read()
        if not ok:
            break
        if idx % FACE_EVERY_N == 0:
            _, faces = detector.detect(frame)
            if faces is not None and len(faces) > 0:
                # largest face by area
                f = max(faces, key=lambda r: r[2] * r[3])
                x, y, fw, fh, score = float(f[0]), float(f[1]), float(f[2]), float(f[3]), float(f[14])
                samples.append({
                    "t": round(idx / fps, 3),
                    "bbox": {
                        "x": round(max(0.0, x / w), 4),
                        "y": round(max(0.0, y / h), 4),
                        "w": round(min(1.0, fw / w), 4),
                        "h": round(min(1.0, fh / h), 4),
                    },
                    "confidence": round(score, 3),
                })
        idx += 1
    cap.release()
    return {"fps": round(fps / FACE_EVERY_N, 2), "samples": samples}


def main() -> int:
    if len(sys.argv) < 4:
        print("usage: media_analyze.py <video> <wav16k> <out.json> [models_dir]",
              file=sys.stderr)
        return 2
    video, wav, out_path = sys.argv[1], sys.argv[2], sys.argv[3]
    models = sys.argv[4] if len(sys.argv) > 4 else os.path.join(
        os.path.dirname(os.path.abspath(__file__)), "models")

    result = {
        "voice": vad_segments(wav, os.path.join(models, "silero_vad.onnx")),
        "face": face_track(video, os.path.join(models, "face_detection_yunet_2023mar.onnx")),
    }
    with open(out_path, "w") as fh:
        json.dump(result, fh)
    return 0


if __name__ == "__main__":
    sys.exit(main())
