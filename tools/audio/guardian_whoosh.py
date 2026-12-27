#!/usr/bin/env python3
"""Bake the Guardian's four air cuts. Only the finished WAVs ship in the game."""
import math
import random
import struct
import wave
from pathlib import Path

RATE = 24000
HERE = Path(__file__).resolve().parent
DEST = HERE.parents[1] / 'internal' / 'render' / 'audio'


def unit_rms(samples):
    level = math.sqrt(sum(x * x for x in samples) / len(samples))
    return [x / level for x in samples]


def remove_rumble(samples):
    # A puff against the microphone in the first take would mask the blade.
    a = 1 - math.exp(-2 * math.pi * 115 / RATE)
    for _ in range(2):
        low = 0.
        for i, x in enumerate(samples):
            low += a * (x - low)
            samples[i] = x - low


def whoosh(source, heavy: bool, variant: int) -> list[int]:
    rng = random.Random(4808 + 71 * variant + 273 * heavy)
    duration = (.319 if heavy else .243) + .008 * variant
    apex = (.092 if heavy else .067) + .001 * variant
    speed = (.70 if heavy else 1.) * (.905 if variant else 1.035)
    times = [i / RATE - apex for i in range(round(duration * RATE))]

    def envelope(t):
        span = apex if t < 0 else duration - apex
        return max(0., math.cos(.5 * math.pi * t / span)) ** (2.1 if t < 0 else 3.1)

    # Two 420 ms mono takes. Align the fast pass in each with the contact
    # clock, continuously slowing playback as the blade moves away.
    take = variant ^ int(heavy)
    center = take * .420 + (.134, .164)[take]
    recorded = []
    for t in times:
        pos = (center + speed * (t - .29 * .04 * math.log(math.cosh(t / .04)))) * RATE
        j = int(pos)
        x = source[j] + (pos - j) * (source[j + 1] - source[j])
        recorded.append(x * envelope(t) ** .68)
    remove_rumble(recorded)
    recorded = unit_rms(recorded)

    def air_band(hz, drop, q, delay, power):
        # A moving band-pass confines turbulence to a falling band. The
        # edge passes first, followed by the lower rush from the blade.
        x1 = x2 = y1 = y2 = 0.
        band = []
        for t in times:
            t -= delay
            x = rng.uniform(-1, 1)
            w = speed * (hz - drop * math.tanh(t / (apex * .64))) * 2 * math.pi / RATE
            a = math.sin(w) / (2 * q)
            y = (a * (x - x2) + 2 * math.cos(w) * y1 - (1 - a) * y2) / (1 + a)
            band.append(y * envelope(t) ** power / math.sqrt(a))
            x2, x1, y2, y1 = x1, x, y1, y
        return unit_rms(band)

    body = air_band(236, 115, 1.6, .010, 1.3)
    edge = air_band(1820, 1020, 1.1, -.010, 1.65)
    body_gain, edge_gain = (.54, .23) if heavy else (.42, .26)
    mixed = [math.tanh(.25 * (.87 * r + body_gain * b + edge_gain * e))
             for r, b, e in zip(recorded, body, edge)]
    scale = 32767 * (.122 if heavy else .110)
    pcm = [round(scale * x) for x in unit_rms(mixed)]
    pcm[0] = pcm[-1] = 0
    return pcm


def main() -> None:
    with wave.open(str(HERE / 'guardian_air_source.wav'), 'rb') as src:
        frames = src.getnframes()
        if (src.getnchannels(), src.getsampwidth(), src.getframerate(), frames) != (1, 2, RATE, 20160):
            raise ValueError('Expected two 420 ms mono PCM16 takes at 24 kHz')
        source = struct.unpack(f'<{frames}h', src.readframes(frames))
    for heavy, name in [(False, 'guardian_air'), (True, 'guardian_heavy_air')]:
        for variant in (0, 1):
            pcm = whoosh(source, heavy, variant)
            with wave.open(str(DEST / f'{name}{variant}.wav'), 'wb') as out:
                out.setnchannels(1)
                out.setsampwidth(2)
                out.setframerate(RATE)
                out.writeframes(struct.pack(f'<{len(pcm)}h', *pcm))


if __name__ == '__main__':
    main()
