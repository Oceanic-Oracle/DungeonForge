#!/usr/bin/env python3
"""Generate original, noise-only sword airflow; no hit or tonal components.

The existing swing recordings are still used by enemies and room ambience.
These four mono PCM effects are dedicated to the Guardian's audible swing.
Run from anywhere; results are deterministic and embedded by the client.
"""
import math
import random
import struct
import wave
from pathlib import Path

RATE = 24000
DEST = Path(__file__).resolve().parents[2] / 'internal' / 'render' / 'audio'


def whoosh(heavy: bool, variant: int) -> list[int]:
    rng = random.Random(4808 + 71 * variant + 273 * heavy)
    duration = (.255 if heavy else .205) + .008 * variant
    apex = (.087 if heavy else .067) + .002 * variant
    samples = []
    low_dc = mid = hi_dc = edge = 0.0
    phase = variant * 1.7
    coeff = lambda hz: 1 - math.exp(-2 * math.pi * hz / RATE)
    mid_hp, hi_hp = coeff(145 if heavy else 220), coeff(760 if heavy else 1020)
    for i in range(round(duration * RATE)):
        t = i / RATE
        if t < apex:
            env = math.sin(math.pi / 2 * t / apex) ** 2.4
        else:
            env = math.cos(math.pi / 2 * min(1, (t - apex) / (duration - apex))) ** 2.6
        # A wider blade moves more air; the edge speeds up and brightens
        # near the apex, then softens as it passes. Both sources are noise.
        air = rng.uniform(-1, 1)
        low_dc += mid_hp * (air - low_dc)
        mid += coeff((780 if heavy else 1020) + 620 * env) * (air - low_dc - mid)
        hiss = rng.uniform(-1, 1)
        hi_dc += hi_hp * (hiss - hi_dc)
        edge += coeff((2100 if heavy else 2700) + (2700 if heavy else 3200) * env) * (hiss - hi_dc - edge)
        # Smooth turbulence, not a series of separate knocks or metallic
        # transients. The soft limiter only levels stochastic excursions.
        gust = 1 + .055 * math.sin(t * (105 + 8 * variant) + phase)
        mix = (.85 if heavy else .63) * mid + (.49 if heavy else .64) * edge
        samples.append(math.tanh(2.8 * mix) * env * gust)
    rms = math.sqrt(sum(x * x for x in samples) / len(samples))
    scale = min((.126 if heavy else .112) / max(rms, 1e-8), .71 / max(map(abs, samples)))
    pcm = [round(32767 * scale * x) for x in samples]
    pcm[0] = pcm[-1] = 0
    return pcm


def main() -> None:
    for heavy, name in [(False, 'guardian_air'), (True, 'guardian_heavy_air')]:
        for variant in (0, 1):
            pcm = whoosh(heavy, variant)
            with wave.open(str(DEST / f'{name}{variant}.wav'), 'wb') as out:
                out.setnchannels(1)
                out.setsampwidth(2)
                out.setframerate(RATE)
                out.writeframes(struct.pack(f'<{len(pcm)}h', *pcm))


if __name__ == '__main__':
    main()
